//! Hot-path numerics for RippleOps ingest + hybrid search.
//! Hash embeddings match the Python `MockEmbedder` algorithm byte-for-byte.

use sha2::{Digest, Sha256};

/// Deterministic bag-of-tokens embedding (same as Python `_hash_embed`).
pub fn hash_embed(text: &str, dims: usize) -> Vec<f32> {
    let dims = dims.max(8);
    let mut vec = vec![0.0f32; dims];
    let lower = text.to_lowercase();
    let mut tokens: Vec<&str> = lower.split_whitespace().collect();
    if tokens.is_empty() {
        tokens.push("empty");
    }
    for tok in tokens {
        let digest = Sha256::digest(tok.as_bytes());
        let bytes = digest.as_slice();
        let mut i = 0;
        while i + 1 < bytes.len() {
            let idx = (bytes[i] as usize) % dims;
            let sign = if bytes[i + 1] % 2 == 0 { 1.0 } else { -1.0 };
            vec[idx] += sign;
            i += 2;
        }
    }
    l2_normalize(&mut vec);
    vec
}

pub fn hash_embed_batch(texts: &[String], dims: usize) -> Vec<Vec<f32>> {
    texts.iter().map(|t| hash_embed(t, dims)).collect()
}

pub fn l2_normalize(vec: &mut [f32]) {
    let mut norm = 0.0f32;
    for x in vec.iter() {
        norm += x * x;
    }
    let norm = norm.sqrt();
    let norm = if norm == 0.0 { 1.0 } else { norm };
    for x in vec.iter_mut() {
        *x /= norm;
    }
}

pub fn cosine(a: &[f32], b: &[f32]) -> f32 {
    let n = a.len().min(b.len());
    if n == 0 {
        return 0.0;
    }
    let mut dot = 0.0f32;
    let mut na = 0.0f32;
    let mut nb = 0.0f32;
    for i in 0..n {
        dot += a[i] * b[i];
        na += a[i] * a[i];
        nb += b[i] * b[i];
    }
    if na == 0.0 || nb == 0.0 {
        return 0.0;
    }
    dot / (na.sqrt() * nb.sqrt())
}

/// Bilingual keyword scorer aligned with Go `keywordScore` / synonym map.
pub fn keyword_score(query: &str, text: &str) -> f32 {
    if query.is_empty() {
        return 0.0;
    }
    let t = text.to_lowercase();
    let mut score = 0.0f32;
    for tok in query.to_lowercase().split_whitespace() {
        let tok = tok.trim_matches(|c: char| matches!(c, '.' | ',' | '?' | '!' | ';' | ':' | '"' | '\''));
        if tok.is_empty() {
            continue;
        }
        if t.contains(tok) {
            score += 1.0;
        }
        for syn in bilingual_synonyms(tok) {
            if t.contains(syn) {
                score += 0.8;
            }
        }
    }
    score
}

fn bilingual_synonyms(tok: &str) -> &'static [&'static str] {
    match tok {
        "pressure" => &["pressure", "drop", "pressure drop"],
        "drop" => &["pressure", "pressure drop"],
        "vastundi" => &["pressure", "drop", "pressure drop"],
        "dabav" => &["pressure", "drop"],
        "seal" => &["seal", "discharge", "gasket"],
        "seel" => &["seal", "discharge"],
        "stock" => &["seal", "inventory", "bin", "qty"],
        "unda" => &["seal", "stock", "inventory"],
        "hai" => &["stock", "inventory"],
        "compressor" => &["compressor", "line 3", "line3"],
        "kompressor" => &["compressor", "line 3"],
        "line" => &["line 3", "compressor", "line3"],
        "3" => &["line 3"],
        "last" => &["ticket", "resolved", "seal", "fix"],
        "chesaru" => &["replaced", "seal", "fix"],
        "kiya" => &["replaced", "fix"],
        "bearing" => &["bearing", "vibration"],
        "vibration" => &["bearing", "vibration", "alarm"],
        "leak" => &["leak", "seal", "valve"],
        "valve" => &["valve", "discharge", "seal"],
        _ => &[],
    }
}

/// Ultra-fast voice intent (mirrors Go ClassifyIntent rules).
pub fn voice_intent(text: &str) -> &'static str {
    let t = text.to_lowercase();
    if t.contains("haan") || t.contains("haa") || t.trim() == "yes" || t.contains("confirm") {
        return "confirm_action";
    }
    if t.contains("stock") || t.contains("unda") || t.contains("inventory") || t.contains("bin") {
        return "check_inventory";
    }
    if t.contains("work order") || t.contains("create cheyy") || t.contains("assign") {
        return "propose_work_order";
    }
    if t.contains("fix ches") || t.contains("learn") || t.contains("dictate") {
        return "capture_fix";
    }
    "search_knowledge"
}

#[derive(Clone, Debug)]
pub struct RankHit {
    pub index: usize,
    pub score: f32,
}

/// Hybrid rank: 0.35 * keyword + 0.65 * cosine (same blend as Go MemoryStore).
pub fn hybrid_rank(
    query: &str,
    texts: &[String],
    query_embedding: Option<&[f32]>,
    chunk_embeddings: Option<&[Vec<f32>]>,
    top_k: usize,
) -> Vec<RankHit> {
    let top_k = top_k.max(1);
    let mut hits: Vec<RankHit> = Vec::with_capacity(texts.len());
    for (i, text) in texts.iter().enumerate() {
        let mut score = keyword_score(query, text);
        if let (Some(q), Some(embs)) = (query_embedding, chunk_embeddings) {
            if let Some(ce) = embs.get(i) {
                if !q.is_empty() && !ce.is_empty() {
                    score = 0.35 * score + 0.65 * cosine(q, ce);
                }
            }
        }
        if score > 0.0 {
            hits.push(RankHit { index: i, score });
        }
    }
    hits.sort_by(|a, b| b.score.partial_cmp(&a.score).unwrap_or(std::cmp::Ordering::Equal));
    if hits.len() > top_k {
        hits.truncate(top_k);
    }
    hits
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn hash_embed_stable_and_unit() {
        let a = hash_embed("pressure drop seal", 32);
        let b = hash_embed("pressure drop seal", 32);
        assert_eq!(a, b);
        let norm: f32 = a.iter().map(|x| x * x).sum::<f32>().sqrt();
        assert!((norm - 1.0).abs() < 1e-4);
    }

    #[test]
    fn cosine_self_is_one() {
        let v = hash_embed("seal stock bin", 64);
        assert!((cosine(&v, &v) - 1.0).abs() < 1e-5);
    }

    #[test]
    fn keyword_finds_pressure() {
        let s = keyword_score("pressure drop vastundi", "Line 3 compressor pressure drop resolved");
        assert!(s > 1.0);
    }

    #[test]
    fn hybrid_ranks_relevant_first() {
        let texts = vec![
            "inventory unrelated".into(),
            "Line 3 compressor pressure drop seal SEAL-DV-22".into(),
            "coffee machine".into(),
        ];
        let hits = hybrid_rank("pressure drop seal", &texts, None, None, 2);
        assert_eq!(hits[0].index, 1);
    }

    #[test]
    fn voice_intent_rules() {
        assert_eq!(voice_intent("seal stock unda?"), "check_inventory");
        assert_eq!(voice_intent("Haan"), "confirm_action");
        assert_eq!(voice_intent("pressure drop vastundi"), "search_knowledge");
    }
}

#[cfg(test)]
mod throughput {
    use super::*;
    use std::time::Instant;

    #[test]
    fn throughput_hash_and_rank() {
        let texts: Vec<String> = (0..256)
            .map(|i| format!("compressor pressure drop seal inventory sample {i}"))
            .collect();
        let t0 = Instant::now();
        let n = 500;
        for _ in 0..n {
            let _ = hash_embed("pressure drop seal LINE3", 768);
        }
        let embed_elapsed = t0.elapsed();
        let q = hash_embed("pressure drop seal", 768);
        let embs: Vec<Vec<f32>> = texts.iter().map(|t| hash_embed(t, 768)).collect();
        let t1 = Instant::now();
        let m = 200;
        for _ in 0..m {
            let _ = hybrid_rank("pressure drop seal", &texts, Some(&q), Some(&embs), 10);
        }
        let rank_elapsed = t1.elapsed();
        eprintln!(
            "hash_embed: n={n} elapsed={embed_elapsed:?} avg={:?} qps={:.0}",
            embed_elapsed / n,
            n as f64 / embed_elapsed.as_secs_f64()
        );
        eprintln!(
            "hybrid_rank(256 docs): n={m} elapsed={rank_elapsed:?} avg={:?} qps={:.0}",
            rank_elapsed / m,
            m as f64 / rank_elapsed.as_secs_f64()
        );
    }
}
