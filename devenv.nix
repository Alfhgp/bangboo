{ pkgs, ... }:

{
  languages.go = {
    enable = true;
    package = pkgs.go;
  };

  packages = with pkgs; [
    golangci-lint
    sqlite
    goose
  ];
}
