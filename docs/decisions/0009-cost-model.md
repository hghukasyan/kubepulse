# ADR 0009: Separate waste from savings

## Status

Accepted

## Context

Reducing requests does not automatically reduce a cloud bill. Nodes disappear
only when capacity can actually be reclaimed.

## Decision

Report separately:

- requested resource reduction
- observed utilization
- reclaimable node capacity (estimate)
- estimated savings, only with user-provided prices
- realized savings: never claimed in Phase 1

Do not ship fabricated cloud prices.

## Consequences

`waste` can be useful without a pricing file. Dollar figures appear only when
the user supplies rates.
