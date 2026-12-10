{
  lib,
  buildGoModule,
  fetchFromGitHub,
  go_1_27,
  runCommand,
}: let
  hashes = builtins.fromJSON (builtins.readFile ./hashes.json);

  # Builds only need the Go sources and module definitions; docs, screenshots,
  # and CI config are excluded so unrelated resource changes do not alter the
  # source directory or build output.
  root = fetchFromGitHub {
    owner = "27Aaron";
    repo = "PeraPera";
    tag = "v${hashes.version}";
    hash = hashes.srcHash;
  };
in
  # nixpkgs' buildGoModule is constructed via lib.extendMkDerivation, so go is an
  # outer callPackage argument rather than a derivation attribute: setting go on
  # the derivation is silently ignored. The toolchain must be replaced with
  # .override, or go-modules is still built with the default Go.
  (buildGoModule.override { go = go_1_27; }) {
    pname = "perapera";
    version = hashes.version;

    # Prune with runCommand instead of cleanSourceWith: the latter validates the
    # fetched store path at evaluation time and fails in a fresh store because
    # the .drv is not yet realised ("path ... is not valid"; the actual failure
    # when v0.1.6 was released).
    src = runCommand "perapera-src" {} ''
      mkdir -p $out
      cp -r ${root}/cmd ${root}/internal $out/
      install -m 0644 ${root}/go.mod ${root}/go.sum ${root}/LICENSE $out/
    '';

    env.CGO_ENABLED = "0";

    vendorHash = hashes.vendorHash;

    ldflags = [
      "-s"
      "-w"
    ];

    meta = with lib; {
      description = "PeraPera - reading account management and reading challenge automation";
      homepage = "https://github.com/27Aaron/PeraPera";
      license = licenses.mit;
      mainProgram = "perapera";
      platforms = platforms.unix;
    };
  }
