# Contributing to tpmmux

Use [issues] for questions, bug reports and proposals. For a bug, include
the commit, your Go version and the smallest example that shows the
problem. Report [security issues] privately.

Send a pull request against `main`. Keep it to one change and explain
why it's needed. For a bug fix, include a test that fails without it.

Give each behaviour its own test. Use `require` when the test can't
continue and `assert` for the result. Run `go test -race ./...` at the
root of the repo. For changes to the transport, run the
[integration tests] too.

We use [Copywrite] for copyright headers. Run `copywrite headers` from
the root of the repo for new Go files. For GitHub configuration, run
`copywrite headers --dirPath .github`.

[issues]: https://github.com/haldra-sec/tpmmux/issues
[security issues]: SECURITY.md
[integration tests]: integration/TESTING.md
[Copywrite]: https://github.com/hashicorp/copywrite
