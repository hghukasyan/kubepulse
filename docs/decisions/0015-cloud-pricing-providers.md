# ADR 0015: Cloud pricing providers and catalog estimates

## Status

Accepted

## Context

Phase 4 cost estimates required a user-provided pricing file and deliberately
avoided shipping fabricated cloud list prices. Operators still need a way to
discover real public catalog prices for Hetzner Cloud, DigitalOcean, and later
AWS/Azure/GCP without treating those catalogs as their invoice.

## Decision

- Add an extensible `pricing.Provider` interface.
- Ship Hetzner Cloud (`GET /v1/server_types`) and DigitalOcean (`GET /v2/sizes`)
  using official APIs, plus manual JSON configuration.
- Register AWS, Azure, GCP, Vultr, and OVHcloud as explicit stubs.
- Normalize offers into a common model with fixed-point money (micros).
- Cache catalogs locally for offline use; never send workload data to pricing APIs.
- Never silently invent an exact instance price from insufficient node metadata.
- Separate current compute cost, proposed cost, potential savings, and actual
  realized savings (always zero in simulation).
- Flag excluded storage, networking, taxes, managed fees, and negotiated discounts.

## Consequences

`kubepulse pricing update|list`, `cost`, and `compare --dry-run` can show
catalog-based estimates. ADR 0009 still holds: catalog prices are not the
customer's bill, and simulation never claims realized savings.
