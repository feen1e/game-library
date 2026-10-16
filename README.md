## Development

Run db and redis containers

```
podman compose up db redis -d
```

Run go backend (available at http://localhost:1323/)

```
cd backend
go run cmd/api/main.go
```

Run sveltekit frontend (avaialble at http://localhost:5173/)

```
cd frontend
pnpm run dev --open
```
