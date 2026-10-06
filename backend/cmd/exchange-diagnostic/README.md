# Exchange EWS diagnostic for Windows

Build from the repository root:

```sh
cd backend
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o ../dist/AI-Secretary-Exchange-Diagnostic-windows-x64.exe ./cmd/exchange-diagnostic
```

Run in PowerShell or Command Prompt so that the result remains visible:

```powershell
.\AI-Secretary-Exchange-Diagnostic-windows-x64.exe
```

Enter the EWS URL (defaults to `https://e-mail.mts.ru/EWS/Exchange.asmx`),
authentication type, user name and password. The password is hidden during
entry. The tool opens the authenticated user's Inbox and shows the latest ten
messages with date, sender and subject. It uses the application's EWS client
and the connector's `GetItem` shape to read the selected messages.
The tool does not modify mailbox data. The exit code is 0 on success, 1 on an
Exchange failure, and 2 for invalid input.

For scripted use, pipe a JSON object containing `url`, `username`, `password`,
and `auth_type` to standard input.
Do not put credentials on a command line or save them in a repository file.
