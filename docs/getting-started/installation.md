---
description: "How to install Paisa, an open source personal finance manager"
---

# Installation

Paisa is available in two formats: a **Desktop Application** and a **CLI**
(Command Line Interface). Both provide the same list of features, with
the primary difference being how the user interface is launched.

## Desktop Application

=== "Linux"

    * Download the prebuilt [binary](https://github.com/ananthakumaran/paisa/releases/latest) named `paisa-app-linux-amd64.deb`
    * You can install it either by double clicking the deb file or run the following commands in a Terminal

    ```console
    # cd ~/Downloads
    # sudo dpkg -i paisa-app-linux-amd64.deb
    ```

=== "Mac"

    * Download the prebuilt [binary](https://github.com/ananthakumaran/paisa/releases/latest) named `paisa-app-macos-amd64.dmg`
    * Open the dmg file and drag the Paisa app into Application folder
    * Since the app is not signed[^1], Mac will show a warning when
    you try to open the app. You can check the
    [support](https://support.apple.com/en-us/HT202491) page for more
    details. If you don't get any option to open the app, go to the
    Application folder, right click on the icon and select
    open. Usually, this should present you with an option to open.
    * Paisa will store all your journals, configuration files, and other
    related files in a folder named `paisa` which will be located in your
    `Documents` folder. When you open the app on your Mac for the
    first time, a permission dialog will appear. Click Allow, then close and reopen the app.

=== "Windows"

    * Download the prebuilt [binary](https://github.com/ananthakumaran/paisa/releases/latest) named `paisa-app-windows-amd64.exe`
    * Since the app is not signed[^1], Windows will show multiple
    warnings, You might have to click `Keep anyway`, `More info`, `Run
    anyway` etc.
    * Paisa will store all your journals, configuration files, and other
    related files in a folder named `paisa` which will be located in your
    `Documents` folder.

## Third Party Hosted Options [^2]

=== "PikaPods"

    <a href="https://www.pikapods.com/pods?run=paisa" target="_blank"
    rel="noopener" markdown>![Run on PikaPods](../images/pika-pods.svg)</a><br />
    PikaPods lets you run Paisa on a server with a few clicks. It handles app upgrades,
    backup and hosting for you. Make sure to setup a [user
    account](../reference/user-authentication.md) post installation.

## CLI

=== "Linux"

    * Download the prebuilt [binary](https://github.com/ananthakumaran/paisa/releases/latest) named `paisa-cli-linux-amd64`
    * Run the following commands in a Terminal

    ```console
    # cd ~/Downloads
    # mv paisa-cli-linux-amd64 paisa
    # chmod u+x paisa
    # mv paisa /usr/local/bin
    ```

=== "Mac"

    * Download the prebuilt [binary](https://github.com/ananthakumaran/paisa/releases/latest) named `paisa-cli-macos-amd64`
    * Run the following commands in a Terminal

    ```console
    # cd ~/Downloads
    # mv paisa-cli-macos-amd64 paisa
    # chmod u+x paisa
    # xattr -dr com.apple.quarantine paisa
    # mv paisa /usr/local/bin
    ```

=== "Windows"

    * Download the prebuilt [binary](https://github.com/ananthakumaran/paisa/releases/latest) named `paisa-cli-windows-amd64.exe`
    * Since the binary is not signed[^1] with a certificate, you might get
    a warning from Windows. You would have to click `keep anyway`.
    * Run the following command in a Windows PowerShell. Make sure
    you are in the correct folder. You should see something like `PS C:\Users\yourname>`

    ```pwsh-session
    PS C:\Users\john> mv .\Downloads\paisa-cli-windows-amd64.exe .\paisa.exe
    ```

    * The `paisa.exe` binary will be placed in the user's home directory. You
    can access it via PowerShell. Just open a new PowerShell window,
    which will start in the home directory. Then, you can run `.\paisa.exe serve`

!!! tip

    Paisa depends on the **[ledger](https://www.ledger-cli.org/download.html)** binary. The prebuilt
    paisa binaries come with an embedded ledger binary and will use it if
    it's not already installed on your system. If you prefer to install the
    ledger yourself, follow the installation instructions on [ledger](https://www.ledger-cli.org/download.html) site.

## CLI Quick Start

Paisa will store all your journals, configuration files, and other
related files in a folder named `paisa` which will be located in your
`Documents` folder.

=== "Linux"

    ```console
    # paisa serve
    ```

=== "Mac"

    ```console
    # paisa serve
    ```

=== "Windows"

    ```pwsh-session
    PS C:\Users\john> .\paisa.exe serve
    ```

Go to [http://localhost:7500](http://localhost:7500). Read the [tutorial](./tutorial.md) to learn
more.

`paisa serve` binds to `127.0.0.1` by default. To reach Paisa from another
machine, start it with `--host 0.0.0.0` and restrict access with authentication,
a firewall or a reverse proxy. The container images already pass
`--host 0.0.0.0` for you.

## Docker

Paisa CLI is available on GitHub Container Registry as `ghcr.io/aerics84/paisa`.
The default image only supports ledger. `ghcr.io/aerics84/paisa:<version>-hledger`,
`ghcr.io/aerics84/paisa:<version>-beancount` or `ghcr.io/aerics84/paisa:<version>-all` image variants
can be used if you want to use paisa with others.

The container runs as the unprivileged user `10001:10001` and expects its data
in `/data/paisa`. Make the mounted directory writable for that user (or pass
`--user` with your own UID/GID):

=== "Linux"

    ```console
    # mkdir -p /home/john/Documents/paisa/
    # sudo chown -R 10001:10001 /home/john/Documents/paisa/
    # docker run -p 7500:7500 -v /home/john/Documents/paisa/:/data/paisa/ ghcr.io/aerics84/paisa:latest
    ```

    If the directory is already owned by your user, keep it that way and run
    the container with your own IDs instead (the log file needs to be disabled
    because the container's home directory is not writable then):

    ```console
    # docker run --user "$(id -u):$(id -g)" -e PAISA_DISABLE_LOG_FILE=true -p 7500:7500 -v /home/john/Documents/paisa/:/data/paisa/ ghcr.io/aerics84/paisa:latest
    ```

=== "Mac"

    ```console
    # mkdir -p /Users/john/Documents/paisa/
    # docker run -p 7500:7500 -v /Users/john/Documents/paisa/:/data/paisa/ ghcr.io/aerics84/paisa:latest
    ```

=== "Docker Compose"

    ```yaml
    services:
      paisa:
        image: ghcr.io/aerics84/paisa:latest
        user: "1000:1000" # Match the UID:GID that owns ./paisa-data
        environment:
          - PAISA_DISABLE_LOG_FILE=true
        ports:
          - "7500:7500"
        volumes:
          - ./paisa-data:/data/paisa
    ```

!!! note "Upgrading from the old layout"

    Images before 0.8.7.3 ran as root and stored data in
    `/root/Documents/paisa`. Keep the same host directory, change the container
    mount destination to `/data/paisa` and make sure UID/GID `10001:10001` can
    write to it. Paths relative to `paisa.yaml` do not change.

On the first run Paisa offers a short setup wizard. The setup request is
accepted only from localhost by default, which a browser reaching the container
over a published port cannot satisfy (the server sees the Docker bridge
address, not loopback). Choose one of these options:

- Generate the starter content in the mounted volume before serving:

  ```console
  # docker run --rm -w /data/paisa -v /home/john/Documents/paisa/:/data/paisa/ ghcr.io/aerics84/paisa:latest init --regional-profile germany-eu
  ```

  Replace the volume path and profile as needed, then start the container as
  usual.

- Deliberately allow remote setup by adding
  `-e PAISA_ALLOW_REMOTE_ONBOARDING=1` to the `docker run` command. This lets
  anyone who can reach the published port configure the installation, so only
  use it on a trusted network or behind authentication, and remove it once
  setup is complete.

## Nix Flake

Paisa CLI is available as a nix flake.

=== "Linux"

    ```console
    # nix profile install github:ananthakumaran/paisa
    ```

=== "Mac"

    ```console
    # nix profile install github:ananthakumaran/paisa
    ```

[^1]:
    I offer Paisa as a free app, and I don't generate any revenue
    from it. Code signing would require me to pay $99 for Mac and
    approximately $300 for Windows each and every year to get the
    necessary certificates. I can't justify spending that much for
    an app that doesn't generate any income. Unfortunately, as a
    result, you would have to jump through hoops to get it working.

[^2]:
    As the name implies, these are third party hosting solutions
    operated by independent companies. I may receive affiliate
    compensation for linking to their websites.
