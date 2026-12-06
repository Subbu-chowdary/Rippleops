"""Every supported format parses to text with no language model, and a damaged file is skipped, not fatal."""

import io

from rippleops_ingest.parse import html_to_text, parse_corpus, text_from_bytes


def _pdf(text: str) -> bytes:
    """A minimal one-page PDF with one line of text (Helvetica), with a correct cross-reference table."""
    stream = f"BT /F1 12 Tf 72 720 Td ({text}) Tj ET".encode()
    objs = [
        b"<< /Type /Catalog /Pages 2 0 R >>",
        b"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
        b"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
        b"<< /Length " + str(len(stream)).encode() + b" >>\nstream\n" + stream + b"\nendstream",
        b"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
    ]
    out = io.BytesIO()
    out.write(b"%PDF-1.4\n")
    offsets = []
    for i, body in enumerate(objs, start=1):
        offsets.append(out.tell())
        out.write(f"{i} 0 obj\n".encode() + body + b"\nendobj\n")
    xref = out.tell()
    out.write(f"xref\n0 {len(objs) + 1}\n0000000000 65535 f \n".encode())
    for off in offsets:
        out.write(f"{off:010d} 00000 n \n".encode())
    out.write(f"trailer\n<< /Size {len(objs) + 1} /Root 1 0 R >>\nstartxref\n{xref}\n%%EOF\n".encode())
    return out.getvalue()


def _docx() -> bytes:
    from docx import Document

    d = Document()
    d.add_heading("Pump 7 bearing SOP", level=1)
    d.add_paragraph("Step 3: fit a new BRG-6205 and re-grease with 15 g.")
    t = d.add_table(rows=1, cols=2)
    t.rows[0].cells[0].text, t.rows[0].cells[1].text = "Part", "BRG-6205"
    buf = io.BytesIO()
    d.save(buf)
    return buf.getvalue()


def _xlsx() -> bytes:
    from openpyxl import Workbook

    wb = Workbook()
    ws = wb.active
    ws.title = "Stock"
    ws.append(["part", "bin", "qty"])
    ws.append(["SEAL-DV-22", "B-14", 3])
    ws.append([None, None, None])
    buf = io.BytesIO()
    wb.save(buf)
    return buf.getvalue()


def test_pdf_text_with_page_marks():
    text, kind = text_from_bytes(_pdf("Replace seal SEAL-DV-22 per SOP step 4"), ".pdf")
    assert kind == "pdf"
    assert "[page 1]" in text and "SEAL-DV-22" in text


def test_docx_keeps_headings_and_tables():
    text, kind = text_from_bytes(_docx(), ".docx")
    assert kind == "docx"
    assert "# Pump 7 bearing SOP" in text
    assert "BRG-6205" in text and "Part | BRG-6205" in text


def test_xlsx_rows_become_named_fields():
    text, kind = text_from_bytes(_xlsx(), ".xlsx")
    assert kind == "xlsx"
    assert "## Stock" in text
    assert "part=SEAL-DV-22 | bin=B-14 | qty=3" in text


def test_html_drops_tags_scripts_and_styles():
    text = html_to_text("<html><head><style>p{}</style><script>alert(1)</script></head><body><h1>Boiler 2</h1><p>Low steam &amp; burner</p></body></html>")
    assert text == "Boiler 2\n\nLow steam & burner"


def test_a_damaged_file_gives_no_text_instead_of_an_error():
    assert text_from_bytes(b"%PDF-1.4 not really", ".pdf")[0] == ""
    assert text_from_bytes(b"PK\x03\x04 broken", ".docx")[0] == ""
    assert text_from_bytes(b"anything", ".exe")[0] == ""


def test_the_corpus_reads_every_format(tmp_path):
    (tmp_path / "sop.pdf").write_bytes(_pdf("Compressor oil leak ORING-24"))
    (tmp_path / "pump.docx").write_bytes(_docx())
    (tmp_path / "stock.xlsx").write_bytes(_xlsx())
    (tmp_path / "page.html").write_text("<p>Line 2 chiller</p>")
    (tmp_path / "skip.bin").write_bytes(b"\x00\x01")
    kinds = {d.content_type for d in parse_corpus(tmp_path)}
    assert kinds == {"pdf", "docx", "xlsx", "html"}
