{
  description = "Live todo list for coding agents, drawn in a Rex pane";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.05";

  outputs =
    { self, nixpkgs }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "x86_64-darwin"
        "aarch64-darwin"
      ];
      forAllSystems = nixpkgs.lib.genAttrs systems;
      release = builtins.fromJSON (builtins.readFile ./prebuilt.json);
      # Publishing the download must preserve the identity of the sources it was built from.
      src = builtins.path {
        name = "rexpad-source";
        path = self.outPath;
        filter = path: _: path != "${self.outPath}/prebuilt.json";
      };
    in
    {
      packages = forAllSystems (
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
          version = "0.1.0-unstable-${builtins.substring 0 8 self.lastModifiedDate}";
          meta = {
            description = "Live todo list for coding agents, drawn in a Rex pane";
            homepage = "https://github.com/mathjiajia/rexpad";
            license = pkgs.lib.licenses.mit;
            mainProgram = "rexpad";
          };
        in
        {
          rexpad-source = (pkgs.buildGoModule.override { go = pkgs.go_1_27; }) {
            pname = "rexpad";
            inherit version src meta;
            vendorHash = "sha256-KQLcYktENU7fCsAH0RCp7zV1Y/YWkheRB05BNCA6F9s=";
          };

          rexpad =
            if system == "aarch64-darwin" && (release.source or null) == builtins.baseNameOf src then
              pkgs.fetchzip {
                name = "rexpad-${version}";
                inherit (release) url hash;
                inherit meta;
              }
            else
              self.packages.${system}.rexpad-source;

          default = self.packages.${system}.rexpad;
        }
      );
    };
}
