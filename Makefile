.PHONY: tidy windows linux test

BINARY := AugustusLauncher
LDFLAGS := -s -w

tidy:
	go mod tidy

windows:
	GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY).exe .

linux:
	GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) .

test:
	go test ./...
