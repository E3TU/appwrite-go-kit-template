# appwrite-go-kit-template

Runnable Gin service showing `appwrite-go-kit` end to end: env config, optional
capabilities, guarded routes, database CRUD and storage uploads.

Targets self-hosted Appwrite 2.7.x. Requires Go 1.26.11 or newer.

## Clone both repositories side by side

```
somewhere/
├── appwrite-go-kit/            # the library
└── appwrite-go-kit-template/   # this repo
```

`go.mod` uses `replace github.com/e3tu/appwrite-base => ../appwrite-go-kit`.
Once the library is tagged and pushed, swap that line for a versioned require.

## Appwrite setup

1. Create a project in your self-hosted instance.
2. Create an API key with `databases`, `tables`, `rows` and `files` scopes.
3. Create a database, then a `todos` table inside it with columns:
   - `title` - `varchar`, size `255`, required
   - `desc` - `text`, not required
   - `completed` - `boolean`, not required
4. Optionally create a storage bucket, then set `APPWRITE_STORAGE_BUCKET`.

## Run

```
cp .env.example .env
# fill in project id, API key, endpoint, database id
go run .
```

`.env` is loaded automatically. Variables already exported in the shell win
over the file, so containers and CI can inject real values instead.

## Routes

| Method | Path                       | Needs             |
|--------|----------------------------|-------------------|
| OPTIONS| any `/v1/...`              | allowed origin    |
| GET    | `/healthz`                 | nothing           |
| GET    | `/v1/capabilities`      | nothing           |
| POST   | `/v1/register`             | auth              |
| POST   | `/v1/login`                | auth              |
| POST   | `/v1/logout`               | auth + session    |
| GET    | `/v1/todos`                | db                |
| POST   | `/v1/todos`                | db + session      |
| PUT    | `/v1/todos/:id`            | db + session      |
| DELETE | `/v1/todos/:id`            | db + session      |
| GET    | `/v1/me`                   | auth + session    |
| POST   | `/v1/files`                | storage + session |
| GET    | `/v1/files/:id/url`        | storage           |
| POST   | `/v1/functions/:id/execute`| functions + session |

"session" means the `a_session_<project>` cookie from a signed-in Appwrite user.

`POST /v1/register` creates an account and returns 201; it does not log the
user in. `POST /v1/login` sets the `a_session_<project>` cookie. `POST /v1/logout`
deletes the current session and clears the cookie.

CORS: set `APPWRITE_ALLOWED_ORIGINS` to a comma-separated list of browser
origins (e.g. `http://localhost:5173`). For local frontends set
`APPWRITE_DEV_MODE=true` instead, which allows ports 5173, 3000 and 4173 on
localhost and 127.0.0.1. Empty means same-origin only, and `*` is rejected
because the API uses credentialed requests. Rejected origins are printed at
startup and per request.

## What to look at

- `internal/config/config.go` - the only file that reads env.
- `internal/router/router.go` - routes exist only for enabled capabilities.
- `internal/handlers/todos.go` - row CRUD with `query.*` helpers.
- `internal/handlers/files.go` - upload plus file URL built from `Endpoint`.
