use std::net::SocketAddr;

use axum::{
    extract::State,
    http::StatusCode,
    routing::{get, post},
    Json, Router,
};
use rippleops_fast::{hash_embed_batch, hybrid_rank, voice_intent};
use serde::{Deserialize, Serialize};
use tower_http::cors::CorsLayer;
use tower_http::trace::TraceLayer;
use tracing_subscriber::{layer::SubscriberExt, util::SubscriberInitExt};

#[derive(Clone)]
struct AppState {
    default_dims: usize,
}

#[derive(Deserialize)]
struct EmbedReq {
    texts: Vec<String>,
    #[serde(default)]
    dims: Option<usize>,
}

#[derive(Serialize)]
struct EmbedResp {
    embeddings: Vec<Vec<f32>>,
    dims: usize,
    model: String,
    engine: String,
}

#[derive(Deserialize)]
struct RankReq {
    query: String,
    texts: Vec<String>,
    #[serde(default)]
    query_embedding: Option<Vec<f32>>,
    #[serde(default)]
    chunk_embeddings: Option<Vec<Vec<f32>>>,
    #[serde(default = "default_top_k")]
    top_k: usize,
}

fn default_top_k() -> usize {
    5
}

#[derive(Serialize)]
struct RankHitOut {
    index: usize,
    score: f32,
}

#[derive(Serialize)]
struct RankResp {
    hits: Vec<RankHitOut>,
    engine: String,
}

#[tokio::main]
async fn main() {
    tracing_subscriber::registry()
        .with(tracing_subscriber::EnvFilter::try_from_default_env().unwrap_or_else(|_| "info".into()))
        .with(tracing_subscriber::fmt::layer().json())
        .init();

    let dims: usize = std::env::var("RIPPLEOPS_EMBEDDING_DIMS")
        .ok()
        .and_then(|s| s.parse().ok())
        .unwrap_or(768);
    let addr: SocketAddr = std::env::var("FAST_HTTP_ADDR")
        .unwrap_or_else(|_| "0.0.0.0:8087".into())
        .parse()
        .expect("FAST_HTTP_ADDR");

    let app = Router::new()
        .route("/healthz", get(healthz))
        .route("/v1/embed/hash", post(embed_hash))
        .route("/v1/rank/hybrid", post(rank_hybrid))
        .route("/v1/voice/intent", post(voice_intent_api))
        .layer(CorsLayer::permissive())
        .layer(TraceLayer::new_for_http())
        .with_state(AppState { default_dims: dims });

    tracing::info!(%addr, dims, "rippleops-fast listening");
    let listener = tokio::net::TcpListener::bind(addr).await.expect("bind");
    axum::serve(listener, app)
        .with_graceful_shutdown(shutdown_signal())
        .await
        .expect("serve");
}

async fn healthz(State(state): State<AppState>) -> Json<serde_json::Value> {
    Json(serde_json::json!({
        "status": "ok",
        "service": "rippleops-fast",
        "engine": "rust",
        "default_dims": state.default_dims,
        "endpoints": ["/v1/embed/hash", "/v1/rank/hybrid", "/v1/voice/intent"],
    }))
}

#[derive(Deserialize)]
struct VoiceIntentReq {
    text: String,
}

#[derive(Serialize)]
struct VoiceIntentResp {
    intent: String,
    engine: String,
}

async fn voice_intent_api(Json(req): Json<VoiceIntentReq>) -> Json<VoiceIntentResp> {
    Json(VoiceIntentResp {
        intent: voice_intent(&req.text).to_string(),
        engine: "rust".into(),
    })
}

async fn embed_hash(
    State(state): State<AppState>,
    Json(req): Json<EmbedReq>,
) -> Result<Json<EmbedResp>, StatusCode> {
    if req.texts.is_empty() {
        return Err(StatusCode::BAD_REQUEST);
    }
    if req.texts.len() > 10_000 {
        return Err(StatusCode::PAYLOAD_TOO_LARGE);
    }
    let dims = req.dims.unwrap_or(state.default_dims).clamp(8, 4096);
    let embeddings = hash_embed_batch(&req.texts, dims);
    Ok(Json(EmbedResp {
        embeddings,
        dims,
        model: "rust-hash-v1".into(),
        engine: "rust".into(),
    }))
}

async fn rank_hybrid(Json(req): Json<RankReq>) -> Result<Json<RankResp>, StatusCode> {
    if req.texts.is_empty() {
        return Err(StatusCode::BAD_REQUEST);
    }
    if req.texts.len() > 50_000 {
        return Err(StatusCode::PAYLOAD_TOO_LARGE);
    }
    let qemb = req.query_embedding.as_deref();
    let cemb = req.chunk_embeddings.as_deref();
    let hits = hybrid_rank(&req.query, &req.texts, qemb, cemb, req.top_k);
    Ok(Json(RankResp {
        hits: hits
            .into_iter()
            .map(|h| RankHitOut {
                index: h.index,
                score: h.score,
            })
            .collect(),
        engine: "rust".into(),
    }))
}

async fn shutdown_signal() {
    let _ = tokio::signal::ctrl_c().await;
}
