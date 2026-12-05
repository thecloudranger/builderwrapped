# builderwrapped

```sh
npx builderwrapped
```

Your year as an AI builder, drawn from what's on your machine. This package is a small
launcher: on first run it downloads the builderwrapped binary for this version from the
GitHub release, checks it against the release's `checksums.txt`, and caches it in
`~/.cache/builderwrapped/`. The binary itself reads only local files and makes no network
calls.

Other ways to install, and what it reads: https://github.com/thecloudranger/builderwrapped
