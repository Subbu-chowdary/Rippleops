"""Production-grade structured logging for Python workers (structlog + OTel correlation)."""

from __future__ import annotations

import logging
import os
import sys

import structlog


def configure_logging() -> None:
    level = os.getenv("RIPPLEOPS_LOG_LEVEL", "info").upper()
    log_format = os.getenv("RIPPLEOPS_LOG_FORMAT", "json").lower()

    shared = [
        structlog.contextvars.merge_contextvars,
        structlog.processors.add_log_level,
        structlog.processors.TimeStamper(fmt="iso"),
        structlog.processors.StackInfoRenderer(),
        structlog.processors.format_exc_info,
    ]

    if log_format == "text":
        renderer: structlog.types.Processor = structlog.dev.ConsoleRenderer()
    else:
        renderer = structlog.processors.JSONRenderer()

    structlog.configure(
        processors=[*shared, renderer],
        wrapper_class=structlog.make_filtering_bound_logger(getattr(logging, level, logging.INFO)),
        context_class=dict,
        logger_factory=structlog.PrintLoggerFactory(file=sys.stdout),
        cache_logger_on_first_use=True,
    )


def get_logger(name: str = "rippleops.workers"):
    return structlog.get_logger(name)
