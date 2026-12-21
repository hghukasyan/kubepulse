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
- estimated savings, only with user-provided prices or fetched provider catalogs
- realized savings: never claimed in simulation

Do not fabricate per-customer invoice prices. Public provider catalogs (see
ADR 0015) are allowed as labeled estimates and must not be described as the
customer's actual cloud bill.

## Consequences

`waste` can be useful without a pricing file. Dollar figures appear when the
user supplies rates or when a cached/official catalog covers the nodes.
