{
  description = "PeraPera - reading account management and reading challenge automation";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
  };

  outputs = {
    self,
    nixpkgs,
  }: let
    systems = [
      "x86_64-linux"
      "aarch64-linux"
      "aarch64-darwin"
    ];

    forAllSystems = nixpkgs.lib.genAttrs systems;
  in {
    packages = forAllSystems (
      system: let
        pkgs = import nixpkgs {
          inherit system;
        };
      in rec {
        perapera = pkgs.callPackage ./nix/perapera.nix {};
        default = perapera;
      }
    );

    apps = forAllSystems (system: rec {
      perapera = {
        type = "app";
        program = "${self.packages.${system}.perapera}/bin/perapera";
        meta = {
          description = "PeraPera web console";
          homepage = "https://github.com/27Aaron/PeraPera";
        };
      };
      default = perapera;
    });

    devShells = forAllSystems (
      system: let
        pkgs = import nixpkgs {
          inherit system;
        };
      in {
        default = pkgs.mkShell {
          packages = with pkgs; [
            go
            gopls
            golangci-lint

            # Frontend tooling
            nodejs
            pnpm

            # Local development utilities
            sqlite
          ];
        };
      }
    );
  };
}
