{
  description = "guardrail-integrity: check that nothing in a project weakens the guardrails its preset sets up";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";

  outputs = { self, nixpkgs }:
    let
      systems = [ "aarch64-darwin" "x86_64-darwin" "aarch64-linux" "x86_64-linux" ];
      forAllSystems = f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
    in
    {
      packages = forAllSystems (pkgs: rec {
        # The program alone, with no wrapper: the commands a policy runs get the project's own
        # environment, and git is the project's.
        guardrail-integrity = (pkgs.buildGoModule.override { go = pkgs.go_1_27; }) {
          pname = "guardrail-integrity";
          version = "0.3.0";
          src = ./.;
          subPackages = [ "cmd/guardrail-integrity" ];
          # The hash of the modules go.mod requires. After changing them, empty it, and the build
          # says the new one.
          vendorHash = "sha256-uVw9UIn5YOQ7qZt5mY3DA/I54oOUFBGFB3WOUjG73Eo=";
          env.CGO_ENABLED = 0;
        };
        default = guardrail-integrity;
      });
    };
}
