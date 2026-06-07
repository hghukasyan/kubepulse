# ADR 0006: Bounded in-memory retention

## Status

Accepted

## Context

The data path must support thousands of pods without unbounded history.

## Decision

Store per-container ring buffers with a fixed capacity. Aggregate
incrementally. Do not persist to an embedded database in Phase 1. Snapshots
are explicit JSON exports.

## Consequences

A CLI scan retains only the requested window. Long-term history requires a
future exporter.
