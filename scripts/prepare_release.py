#!/usr/bin/env python3
from __future__ import annotations

import argparse
import hashlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
FORMULA_TEMPLATE = ROOT / "packaging" / "homebrew" / "buildcleaner.rb"


def sha256_file(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open('rb') as fh:
        for chunk in iter(lambda: fh.read(1024 * 1024), b''):
            digest.update(chunk)
    return digest.hexdigest()


def main() -> int:
    parser = argparse.ArgumentParser(description="Prepare release metadata for npm and Homebrew publication")
    parser.add_argument('--version', required=True, help='Semver version without leading v, for example 0.1.0')
    parser.add_argument('--repo', required=True, help='GitHub repo in owner/name format')
    parser.add_argument('--dist-dir', default='dist', help='Directory containing release tarballs')
    parser.add_argument('--formula-asset', default='buildcleaner_{version}_darwin_arm64.tar.gz', help='Asset name used by Homebrew formula')
    args = parser.parse_args()

    dist_dir = (ROOT / args.dist_dir).resolve()
    dist_dir.mkdir(parents=True, exist_ok=True)
    archives = sorted(dist_dir.glob('buildcleaner_*.tar.gz'))
    if not archives:
        raise SystemExit(f'no release archives found in {dist_dir}')

    checksums = []
    sha_map = {}
    for archive in archives:
        sha = sha256_file(archive)
        sha_map[archive.name] = sha
        checksums.append(f'{sha}  {archive.name}')

    checksums_path = dist_dir / 'checksums.txt'
    checksums_path.write_text('\n'.join(checksums) + '\n')

    formula_asset = args.formula_asset.format(version=args.version)
    if formula_asset not in sha_map:
        raise SystemExit(f'formula asset not found: {formula_asset}')

    formula = FORMULA_TEMPLATE.read_text()
    formula = formula.replace('https://github.com/zm2529/BuildCleaner', f'https://github.com/{args.repo}')
    formula = formula.replace('https://github.com/zm2529/BuildCleaner/releases/download/v0.1.0/buildcleaner_0.1.0_darwin_arm64.tar.gz', f'https://github.com/{args.repo}/releases/download/v{args.version}/{formula_asset}')
    formula = formula.replace('REPLACE_WITH_SHA256', sha_map[formula_asset])
    formula_path = dist_dir / 'buildcleaner.rb'
    formula_path.write_text(formula)

    print(f'wrote {checksums_path}')
    print(f'wrote {formula_path}')
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
