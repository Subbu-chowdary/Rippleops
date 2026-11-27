// RippleOps demo Cypher — run against data/rippleops-store with the relate CLI.
// Graph DB pillar: vector SEARCH + traversal for the voice agent evidence bundle.

// 1) Hybrid-style candidate chunks (vector SEARCH once embeddings are loaded)
// CALL ... SEARCH index chunk_embedding ...  // exact Relate SEARCH syntax per release docs

// 2) Expand from a machine to past fix, parts, stock, owner
MATCH (m:Machine {code: 'LINE3-COMP'})
OPTIONAL MATCH (t:Ticket)-[:REPORTED_ON]->(m)
OPTIONAL MATCH (t)-[:RESOLVED_BY]->(f:Fix)
OPTIONAL MATCH (f)-[:USES_PART]->(p:Part)
OPTIONAL MATCH (p)-[s:STOCKED_IN]->(b:Bin)
OPTIONAL MATCH (m)-[:OWNED_BY]->(owner:Person)
RETURN m, t, f, p, s.qty AS qty, b, owner
LIMIT 25;

// 3) Work orders created by the voice agent
MATCH (w:WorkOrder)-[:FOR]->(m:Machine)
OPTIONAL MATCH (w)-[:ASSIGNED_TO]->(person:Person)
OPTIONAL MATCH (ae:ActionEvent)
RETURN w, m, person, ae
LIMIT 25;
