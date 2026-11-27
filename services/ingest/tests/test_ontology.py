from rippleops_ingest.ontology import map_ontology
from rippleops_ingest.semantics import enrich_semantics


def test_ontology_and_semantics():
    entities = [{"id": "m1", "labels": ["Machine"], "properties": {"code": "LINE3-COMP"}}]
    edges = [{"id": "e1", "type": "MENTIONS", "from": "c1", "to": "m1"}]
    ont = map_ontology(entities, edges)
    assert ont["entities"][0]["properties"]["ontology_primitive"] == "Entity"
    sem = enrich_semantics(
        [{"id": "c1", "text": "x", "language": "en", "mentions": ["m1"], "embedding": [0.1]}],
        ont,
    )
    assert sem["chunks"][0]["semantics"]["kind"] == "evidence"
