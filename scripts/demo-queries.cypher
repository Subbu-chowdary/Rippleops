// RippleOps demo Cypher — run with: ./scripts/inspect.sh "<query>"  (or paste into the relate CLI)
// Store: data/rippleops-store/demo (Relate directory store).

// 1) Everything that is not a text chunk (the plant knowledge graph)
MATCH (n) WHERE NOT n:Chunk RETURN labels(n)[0] AS label, n.id AS id, n.name AS name LIMIT 25;

// 2) The multi-hop story the voice agent answers:
//    machine <- ticket -> fix -> part -> bin, plus the machine owner
MATCH (m:Machine)<-[:REPORTED_ON]-(t:Ticket)-[:RESOLVED_BY]->(f:Fix)-[:USES_PART]->(p:Part)-[:STOCKED_IN]->(b:Bin)
OPTIONAL MATCH (m)-[:OWNED_BY]->(owner:Person)
RETURN m.code, t.id, f.description, p.code, b.code, b.location, owner.name;

// 3) Evidence: which text chunks mention the machine, and where they come from
MATCH (c:Chunk)-[:MENTIONS]->(m:Machine {code: 'LINE3-COMP'})
MATCH (c)-[:FROM]->(d:Document)
RETURN d.title, c.id, substring(c.text, 0, 90) AS excerpt;

// 4) Full-text index over chunks (exact names, codes)
//    CALL db.index.fulltext.queryNodes('chunk_text', 'seal') YIELD node, score RETURN node.id, score;

// 5) Work orders created by the voice agent after confirmation (empty until you confirm one)
MATCH (w:WorkOrder)-[:FOR]->(m:Machine)
OPTIONAL MATCH (w)-[:ASSIGNED_TO]->(person:Person)
RETURN w.id, m.code, person.name;
