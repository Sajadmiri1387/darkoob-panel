# Tunnel engine roadmap

Planned adapters (not implemented in this foundation):

| Engine | Planned role |
| --- | --- |
| WireGuard | Encrypted site-to-site and multi-hop links |
| GRE | Lightweight routed tunnel transport |
| FRP | Reverse TCP/UDP forwarding |
| Backhaul | TCP/UDP relay transport |
| Xray | Proxy/inbound integration |
| SSH | Restricted diagnostics and maintenance |

Transport and overlay are separate concepts. The planner must model encapsulation, encryption, routing, and port-forwarding as distinct layers.
