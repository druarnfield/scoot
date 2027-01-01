# Install scoot

For the operator who puts scoot on a server: how to install the image or the binary, carry the image to a server that can't reach the registry, start a project, check that the server can run it, and give the image the commands the other pages write.

Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

You'll need:

- the version that your project's `engine` key names, which is 0.3.2 on this page;
- for the image, Docker on a `linux/amd64` server;
- for the binary, Linux on x86-64 with glibc 2.34 or newer, or Windows on x86-64;
- for a server that can't reach the registry, a second machine that can, and a way to copy a file across;
- for the last check, your project on the server and its variables in a file or in the shell.

A **release** is one engine version, published as an image and two binaries from one commit. Install the one whose version is your project's `engine`: scoot refuses a project written for another version, and nothing updates scoot but you.

## The image

The **image** is a release as a container image, at `ghcr.io/druarnfield/scoot`. Its tag is exactly the engine version: there is no `latest`, and a tag is never pushed twice.

1. Pull the image.

   ```sh
   docker pull ghcr.io/druarnfield/scoot:0.3.2
   ```

2. Run `doctor` with no project. The image's entrypoint is `scoot`, so the command line starts at the subcommand, and every check should read `ok`.

   ```
   $ docker run --rm ghcr.io/druarnfield/scoot:0.3.2 doctor
   ok       engine_version engine: engine 0.3.2, DuckDB v2.0.1
   ok       ca_bundle /etc/ssl/certs/ca-certificates.crt: SSL_CERT_FILE: readable; holds 150 certificates
   ok       temp_dir /tmp/scoot: writable; 927.1 GiB free
   ok       memory_limit engine: the DuckDB memory limit is 50.2 GiB (DuckDB's default, about 80% of the machine's memory, or of the limit of its container or cgroup)
   4 checks, 0 failed, 0 warnings.
   ```

The image is `linux/amd64`, has no shell, and holds no project and no private CA: [Supply a CA bundle](connect-to-a-sql-server-whose-certificate-is-refused.md#supply-a-ca-bundle) has how to give it one. Your project arrives as a bind mount at `/project`, the image's working directory, as in [the last check](#check-that-the-server-can-run-your-project). You can bake it into an image of your own instead.

## The image, on a server that can't reach the registry

A server that can't reach GHCR takes the image as a file.

1. On a machine that can reach GHCR, pull the image and save it to a file.

   ```sh
   docker pull ghcr.io/druarnfield/scoot:0.3.2
   docker save ghcr.io/druarnfield/scoot:0.3.2 -o scoot-0.3.2.tar
   ```

2. Copy `scoot-0.3.2.tar` to the server. It is about 130 MB.

3. On the server, load it. Docker answers with the image's name.

   ```
   $ docker load -i scoot-0.3.2.tar
   Loaded image: ghcr.io/druarnfield/scoot:0.3.2
   ```

4. Run `doctor` as in [step 2 above](#the-image).

Scoot loads no DuckDB extension and never downloads anything at run time, so the server needs no access beyond its databases.

## The binary

A **binary** is a release as one program file. Each [GitHub release](https://github.com/druarnfield/scoot/releases) holds two, and the sums of both:

| File | For |
|---|---|
| `scoot-<version>-linux-amd64.tar.gz` | Linux on x86-64 |
| `scoot-<version>-windows-amd64.zip` | Windows on x86-64 |
| `SHA256SUMS` | The SHA-256 of each archive |

There is no installer: you check the archive, unpack it and put the program where you want it.

### On Linux

1. Download `scoot-0.3.2-linux-amd64.tar.gz` and `SHA256SUMS` from the release into one folder.

2. Check the archive against its sum.

   ```
   $ sha256sum --check --ignore-missing SHA256SUMS
   scoot-0.3.2-linux-amd64.tar.gz: OK
   ```

3. Unpack it, and ask the program for its version.

   ```
   $ tar -xzf scoot-0.3.2-linux-amd64.tar.gz
   $ ./scoot-0.3.2-linux-amd64/scoot --version
   scoot 0.3.2
   duckdb v2.0.1
   ```

If the program won't start, the machine is below what the binary needs, or lacks `libstdc++`: [what the binary needs](../reference/releases.md#what-the-binary-needs).

### On Windows

1. Download `scoot-0.3.2-windows-amd64.zip` and `SHA256SUMS` from the release into one folder.

2. In PowerShell, compare the hash with the archive's line in `SHA256SUMS` by eye.

   ```powershell
   Get-FileHash scoot-0.3.2-windows-amd64.zip
   ```

3. Unpack it, and ask the program for its version.

   ```powershell
   Expand-Archive scoot-0.3.2-windows-amd64.zip -DestinationPath .
   .\scoot-0.3.2-windows-amd64\scoot.exe --version
   ```

Windows SmartScreen may warn about a `scoot.exe` that was downloaded, and antivirus software may hold it. Check the archive against `SHA256SUMS`, then allow the file in the way your site does: [what the binary needs](../reference/releases.md#what-the-binary-needs) says why.

Tested in part: [what is tested](../reference/what-is-tested.md#the-windows-binary).

[A release](../reference/releases.md#what-an-archive-holds) says what else each archive holds.

## Start a project

If you have a project already, go on to [the next section](#check-that-the-server-can-run-your-project). Otherwise `scoot init` writes one that is valid as it stands: a project file with one environment, `dev`, the folders a project has, and a `scoot.env` for your login that its `.gitignore` keeps out of the repository. It has no source or pipeline yet.

1. On the machine where you write pipelines, make the project. The folder's name becomes the project's.

   ```sh
   scoot init adventure_works
   ```

   With the image, make the folder first and mount it so that it can be written to. `--user` makes the files yours, where they'd otherwise belong to the image's own user or not be written at all, and `--name` is needed because the folder is always `/project` inside.

   ```sh
   mkdir adventure_works
   docker run --rm --user "$(id -u):$(id -g)" -v "$PWD/adventure_works":/project ghcr.io/druarnfield/scoot:0.3.2 init --name adventure_works
   ```

2. In `scoot_project.yaml`, set `host` and `database` to your own server and the database to load into.

3. Put the login in `scoot.env`, after each `=` and with no quotes. If you use the image, rename the file to `dev.env` and fill it in there: you then give it to Docker, and it can be readable by you alone. [Keep your variables in one file on your own machine](#keep-your-variables-in-one-file-on-your-own-machine) has the commands.

On Windows, `scoot init --windows-auth` leaves the login out, and scoot logs in as your Windows account. [`scoot init`](../reference/scoot-init.md) has every flag, and what it does with files that are there already.

## Check that the server can run your project

A project is a folder with a file `scoot_project.yaml`, a folder `sources` and a folder `pipelines`: [the layout of a project](../reference/project-layout.md). To start a project, write this file in a new folder, or have [`scoot init`](#start-a-project) write one like it: `name` is the name scoot's records keep the project's runs under, and `database` is the database it loads into. Its `engine` key must equal the engine's version exactly, patch included, for the image and for a binary:

```yaml
# scoot_project.yaml
name: adventure_works
engine: 0.3.2
default_environment: prod
environments:
  prod:
    host: {env: WAREHOUSE_HOST}
    database: landing_zone
    user: {env: WAREHOUSE_USER}
    password: {env: WAREHOUSE_PASSWORD}
```

1. Run `doctor` in the project. With the image, mount the project at `/project` and give the variables in an env file, here `/etc/scoot/prod.env`, which holds `NAME=value` lines with no quotes.

   ```sh
   docker run --rm --env-file /etc/scoot/prod.env -v /srv/adventure_works:/project:ro ghcr.io/druarnfield/scoot:0.3.2 doctor
   ```

   With the binary, set the variables in the shell. Run it in the project's directory, or name the directory.

   ```sh
   scoot doctor --project-dir /srv/adventure_works
   ```

2. Read the last line: the number of checks is your project's own, and none should have failed. `doctor` checks the versions, every variable the project refers to, the environment's connection and every source, and writes nothing to a database: [the checks](../reference/doctor-checks.md) has each of them.

   ```
   19 checks, 0 failed, 0 warnings.
   ```

If `environment_connects` fails and says the server `presented a certificate scoot does not accept`, the message lists the ways out, and [Connect to a SQL Server whose certificate is refused](connect-to-a-sql-server-whose-certificate-is-refused.md) has each.

If `engine` and the engine differ, every command but `validate` and `doctor` stops with exit code 2, and the refusal says where that version's release is. Install that release, or follow [Upgrade scoot](upgrade-scoot.md) to move the project to this one:

```
$ docker run --rm --env-file /etc/scoot/prod.env -v /srv/adventure_works:/project:ro ghcr.io/druarnfield/scoot:0.3.2 plan
2026-12-29T10:19:08Z ERROR - engine_version_mismatch: the project is written for engine 0.1.0 and this is engine 0.3.2; they must be equal exactly. Release 0.1.0, as an image and as binaries, is at https://github.com/druarnfield/scoot/releases/tag/v0.1.0
```

## Keep your variables in one file on your own machine

On the machine where you write pipelines, you can put your variables in one file instead of setting them in each shell. The image and the binary read the same file.

1. In the project's directory, write `dev.env`, with a line for each variable the project refers to. The values take no quotes: a quote would be part of the value.

   ```sh
   # dev.env
   WAREHOUSE_HOST=sql01.example.internal
   WAREHOUSE_USER=loader
   WAREHOUSE_PASSWORD=not-a-real-one
   ```

2. Keep it out of the project's repository, because it holds your passwords. Add these two names to the project's `.gitignore`, where a project that `scoot init` started has them already:

   ```text
   dev.env
   scoot.env
   ```

   On Linux, make it readable by you alone with `chmod 600 dev.env`.

3. Give it to the image or to the binary. The flag has the same name for both.

   ```sh
   docker run --rm --env-file dev.env -v "$PWD":/project:ro ghcr.io/druarnfield/scoot:0.3.2 doctor
   scoot doctor --env-file dev.env
   ```

   The image also reads a `scoot.env` in the project, for what `dev.env` lacks, and the binary given `--env-file` doesn't. So keep your variables in one of the two: with both there, a variable you left out of `dev.env` can work in the image and be missing for the binary.

   The binary says which file it read and how many variables it took from it. A variable that your shell sets wins over the file, and isn't counted.

   ```text
   2026-12-31T09:14:02Z INFO - took 3 variables from the env file dev.env
   ```

To leave the flag out with the binary, name the file `scoot.env`: scoot reads a file of that name in the project's directory by itself. Keep the name `dev.env` if you use the image too. The scoot in the image also looks for `scoot.env` in the mounted project, and it runs as user 65532, so a file that only you can read stops it with `permission denied`.

[The env file](../reference/variables.md#the-env-file) has the format in full. If your `dev` server's address is no secret, you can write it in the project file and keep only the password here: [a dev environment with its addresses written in](../reference/variables.md#a-dev-environment-with-its-addresses-written-in).

## Give the image the other pages' commands

The other pages write `scoot run`, as the binary takes it, where the image takes `run`: [calling the image and the binary](../reference/releases.md#calling-the-image-and-the-binary). To give the image those commands as they are written, make `scoot` a short name for the `docker run` line. The line is for bash or zsh:

```sh
scoot() { docker run --rm --env-file /etc/scoot/prod.env -v /srv/adventure_works:/project:ro ghcr.io/druarnfield/scoot:0.3.2 "$@"; }
```

A run writes nothing into the project, so `:ro` stays for every command but `init`, which writes the project and has [a line of its own](#start-a-project).

The image sees only what you mount. A folder that a [`local` source](../reference/local-source.md) reads needs a `-v` of its own, and the source's `root` is the path inside the container: a variable that `root` refers to goes in the env file with the others. Mount it at the path it has on the server, and one path serves both:

```sh
scoot() { docker run --rm --env-file /etc/scoot/prod.env -v /srv/adventure_works:/project:ro -v /srv/sales_share:/srv/sales_share:ro ghcr.io/druarnfield/scoot:0.3.2 "$@"; }
```

Whatever you mount must be readable by user 65532, the user the image runs as. A file or folder that only its owner can read gives `permission denied`: `chmod o+r` the file, and `chmod o+rx` the folder.

An env file holds one line for each variable. A variable of several lines, such as the `private_key` of an [SFTP source](../reference/sftp-source.md), is set in your shell instead: add `-e NAME` to the line, and Docker passes the shell's value on.
