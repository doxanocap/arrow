# deploy

Arrow release scripts. `make release VERSION=x.y.z` runs them in order: `check.sh`, `dist.sh`, `verify.sh`, `publish.sh`, `push.sh`. Any failure stops the release; the push to `origin` is last and asks for confirmation.
