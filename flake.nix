{
  description = "dovetail";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs =
    { self, nixpkgs, ... }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "x86_64-darwin"
        "aarch64-darwin"
      ];
      forAllSystems = f: nixpkgs.lib.genAttrs systems (s: f nixpkgs.legacyPackages.${s});
    in
    {
      packages = forAllSystems (pkgs: {
        default = pkgs.buildGoModule {
          pname = "dovetail";
          version = "0.1.0";
          src = ./.;
          subPackages = [ "cmd/dovetail" ];
          vendorHash = "sha256-b+qXhAOwVWOLyBsFcX3rNYJtcg0eOfkDUcQa1urtcGw=";
          env.CGO_ENABLED = 0;
          ldflags = [
            "-s"
            "-w"
            "-X main.version=0.1.0"
          ];
          meta = {
            description = "Navigable database schema diagrams in the terminal";
            homepage = "https://github.com/awalvie/dovetail";
            license = pkgs.lib.licenses.mit;
            mainProgram = "dovetail";
          };
        };
      });

      apps = nixpkgs.lib.genAttrs systems (system: {
        default = {
          type = "app";
          program = nixpkgs.lib.getExe self.packages.${system}.default;
        };
      });

      devShells = forAllSystems (pkgs: {
        default = pkgs.mkShell {
          packages = with pkgs; [
            go
            postgresql_14
            postgresql_18
            sqlite
            govulncheck
            goreleaser
          ];
          GOTOOLCHAIN = "local";
          # The tests run against each server in this list.
          DOVETAIL_PG_BINS = "${pkgs.postgresql_14}/bin:${pkgs.postgresql_18}/bin";
        };
      });

      formatter = forAllSystems (pkgs: pkgs.nixfmt);
    };
}
