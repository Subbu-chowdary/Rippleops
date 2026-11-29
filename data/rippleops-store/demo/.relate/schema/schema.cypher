CREATE VECTOR INDEX `chunk_embedding` FOR (n:`Chunk`) ON (n.`embedding`) OPTIONS {indexConfig: {`vector.default_search_expansion_factor`: 3.0,`vector.dimensions`: 768,`vector.hnsw.ef_construction`: 100,`vector.hnsw.m`: 16,`vector.quantization.type`: 'BINARY',`vector.similarity_function`: 'COSINE'}};
CREATE FULLTEXT INDEX `chunk_text` FOR (n:`Chunk`) ON EACH [n.`text`] OPTIONS {indexConfig: {`fulltext.analyzer`: 'standard-no-stop-words',`fulltext.eventually_consistent`: false}};
CREATE CONSTRAINT `chunk_id` FOR (n:`Chunk`) REQUIRE (n.`id`) IS UNIQUE;
CREATE CONSTRAINT `machine_code` FOR (n:`Machine`) REQUIRE (n.`code`) IS UNIQUE;
CREATE CONSTRAINT `part_code` FOR (n:`Part`) REQUIRE (n.`code`) IS UNIQUE;
CREATE CONSTRAINT `ticket_id` FOR (n:`Ticket`) REQUIRE (n.`id`) IS UNIQUE;
CREATE CONSTRAINT `wo_id` FOR (n:`WorkOrder`) REQUIRE (n.`id`) IS UNIQUE;
