# oriel

oriel is a read-only web viewer for a motte repository. It shows the files, the history, the commits with their positions, and a search of `main`.

oriel reads through the motte HTTP API with a read grant. It writes nothing.

## Run

```sh
go build -o oriel .
./oriel -api https://motte.example.com -repo native:repo_X -grant-file read.grant -name myrepo
```

| Flag | Meaning |
|---|---|
| `-api` | The motte base URL. |
| `-repo` | The repository, as `native:repo_X`. |
| `-grant-file` | A file that holds a read grant for the repository. oriel reads it again for each request, so a process can refresh it. |
| `-name` | The repository name in the page header. The default is `motte`. |
| `-listen` | The listen address. The default is `127.0.0.1:8099`. |

## Pages

| Path | Page |
|---|---|
| `/` | The tip of `main`, its files and its README. |
| `/+log/REF` | The history of a branch. |
| `/+refs` | The branches and tags. |
| `/+/REV` | A commit. `REV` is a SHA, a branch, or `branch@position`. |
| `/+/REV/PATH` | A file or a directory at a commit. |
| `/+raw/REV/PATH` | The bytes of an image, for READMEs. Other file types are refused. |
| `/+search?q=TEXT` | A search of `main`. |
