# Reporting a vulnerability

If you think you've found a vulnerability in `tpmmux`, please
[report it privately on GitHub][report] or email [security@haldra.nl][email].
Please keep the details out of public issues and pull requests while we
work with you on a fix and coordinate disclosure.

Tell us which commit you used, how to reproduce the problem and what
you expected to happen. A small Go program using a fake transport is
usually enough. Leave out keys, authorization values and raw TPM traffic.

## What happens next

We aim to acknowledge your report within seven days. We'll work with
you to reproduce the problem and agree on when to disclose it.

We publish confirmed vulnerabilities as [GitHub security advisories].
Each advisory lists the affected versions or commits, who is at risk
and how to fix or work around the problem.

## Maintainer

[@bschaatsbergen] is the only maintainer with write or admin access
to `tpmmux` and handles private reports, fixes and disclosure.

[report]: https://github.com/haldra-sec/tpmmux/security/advisories/new
[email]: mailto:security@haldra.nl
[GitHub security advisories]: https://github.com/haldra-sec/tpmmux/security/advisories
[@bschaatsbergen]: https://github.com/bschaatsbergen
