{
  description = "NeoWatch API (Go) — development environment";

  inputs = {
    nixpkgs.url = "github:nixos/nixpkgs/nixos-26.05";
    flake-utils.url = "github:numtide/flake-utils";
  };

  outputs =
    { self, nixpkgs, flake-utils, ... }:
    flake-utils.lib.eachDefaultSystem (
      system:
      let
        pkgs = import nixpkgs { inherit system; };
      in
      {
        devShells.default = pkgs.mkShell {
          name = "neowatch-api-go";

          packages = with pkgs; [
            go
            git
            jq
            curl
          ];

          shellHook = ''
            echo ""
            echo "  neowatch-api-go  |  go $(go version | awk '{print $3}')"
            echo ""
            echo "  go build ./...      — build"
            echo "  go test ./...       — tests"
            echo "  go vet ./...        — vet"
            echo "  go run ./cmd/server — start API on $PORT (3000)"
            echo ""
          '';
        };
      }
    );
}
