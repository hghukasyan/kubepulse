# ADR 0005: Conservative recommendation policy

## Status

Accepted

## Context

Average CPU is a poor rightsizing signal. A container can average 10% CPU and
still throttle every burst. Memory cache can hide working-set demand.

## Decision

- CPU reference usage is based on high percentiles and observed peaks, not
  the mean.
- Downsize only when peak, p95, throttling, and pressure all allow it.
- Increase when throttling, OOM, or sustained pressure is present.
- Never recommend reducing a memory limit.
- Withhold when samples, freshness, or source coverage are insufficient.
- Attach observations, risks, window, and confidence to every result.

## Consequences

The engine will withhold more often than naive recommenders. That is
intentional.
