{ pkgs, ... }:

{
  languages.go = {
    enable = true;
    package = pkgs.go;
  };

  packages = with pkgs; [
    gopls
    gotools
    golangci-lint
    delve
    go-tools
    sqlite
    sqlc
    goose
  ];

  dotenv.disableHint = true;

  enterTest = ''
    go vet ./...
    go test ./...
  '';
}
