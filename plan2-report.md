
## Task 4: The sender — done
- 1bc607d feat(store): a sender forwards waiting changes to billet in order
- `cd store && go test ./local/... ./localcopy/...` exit 0; whole store suite exit 0; `go test -count=4 ./localcopy/` exit 0.
- Waiting counts changes billet hasn't answered (bseq NULL), per the interface's words; an answered change whose echo is still on its way isn't counted.
- The answer-before-echo test holds pushes and refuses changes reads (srv.OnChanges busy) so the follower can't see the write until the answer is in.
