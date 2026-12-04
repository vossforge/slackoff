# Development

You need [Go](https://go.dev/dl/) 1.26 or newer. The client has no build step.

```sh
make test    # gofmt, go vet, tests, leak check, licence check
make build   # build/slackoff
make run     # build and start it
make dist    # archives for macOS and Linux, with checksums and licence texts
go run ./cmd/slackoff -memory -web web/static   # the client from disk: reload shows your change
```

## Checks

- `scripts/leakcheck.sh` fails the build on anything that looks like an e-mail address, a
  home path or a private host name, and on a pronoun other than "they" for the owner.
  Words of your own that must never be published (a name, an employer, a machine) go
  into `info/leakcheck.words` inside the git folder, one pattern per line; that file is
  never committed.
- `scripts/licencecheck.sh` fails when a source file does not name its licence in its
  first lines.

All example data is invented.

## Releases

Release archives (`slackoff_<version>_<system>_<processor>.tar.gz`) hold one program and
nothing to install; check them against `checksums.txt`.

## Licences

[MIT](../LICENSE). Every source file says so. Libraries keep their own licences; archives
and the image carry them in `THIRD_PARTY_LICENSES.txt`.

The name is a joke about letting the agents do the work. Not affiliated with Slack, GitHub
or anyone else; their marks belong to their owners.
