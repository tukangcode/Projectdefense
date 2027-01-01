"""Stage browser dependencies for serving from /static, including their licenses."""
from pathlib import Path
import json
import shutil
import subprocess
import tempfile

STATIC = Path(__file__).resolve().parents[1] / "web" / "static"
PACKAGES = {
    "bootstrap": "5.3.2",
    "bootstrap-icons": "1.11.1",
    "leaflet": "1.9.4",
    "@fontsource/host-grotesk": "5.3.1",
    "@fontsource/jetbrains-mono": "5.3.1",
}


def stage(modules, out):
    out.mkdir()
    versions = {}
    for name in PACKAGES:
        package = modules / name
        versions[name] = json.loads((package / "package.json").read_text(encoding="utf-8"))["version"]
        license_path = next(p for p in package.iterdir() if p.name.lower().startswith("license") and p.is_file())
        shutil.copyfile(license_path, out / (name.split("/")[-1] + "-LICENSE.txt"))

    for path in ("css/bootstrap.min.css", "js/bootstrap.bundle.min.js"):
        shutil.copyfile(modules / "bootstrap/dist" / path, out / Path(path).name)
    icons = modules / "bootstrap-icons/font"
    shutil.copyfile(icons / "bootstrap-icons.css", out / "bootstrap-icons.css")
    shutil.copytree(icons / "fonts", out / "fonts")
    leaflet = modules / "leaflet/dist"
    for path in ("leaflet.css", "leaflet.js"):
        shutil.copyfile(leaflet / path, out / path)
    shutil.copytree(leaflet / "images", out / "images")
    css = []
    for name, family, weights in [
        ("host-grotesk", "Host Grotesk", (400, 500, 600)),
        ("jetbrains-mono", "JetBrains Mono", (400, 500)),
    ]:
        for weight in weights:
            font = f"{name}-latin-{weight}-normal.woff2"
            shutil.copyfile(modules / "@fontsource" / name / "files" / font, out / "fonts" / font)
            css.append("@font-face{font-family:'%s';font-weight:%d;font-style:normal;"
                       "font-display:swap;src:url('fonts/%s') format('woff2')}" % (family, weight, font))
    (out / "fonts.css").write_text("\n".join(css), encoding="utf-8")
    (out / "versions.json").write_text(json.dumps(versions, indent=2), encoding="utf-8")
    print(versions)


def main():
    npm = shutil.which("npm")
    if not npm:
        raise SystemExit("Install Node.js with npm first.")
    with tempfile.TemporaryDirectory(dir=STATIC.parent) as work:
        root = Path(work)
        subprocess.run([npm, "install", "--prefix", work, "--ignore-scripts", "--legacy-peer-deps",
                        "--no-save", "--no-audit", "--no-fund",
                        *(f"{k}@{v}" for k, v in PACKAGES.items())], cwd=root, check=True)
        bundle = root / "bundle"
        stage(root / "node_modules", bundle)
        target = STATIC / "vendor"
        if target.exists():
            if not (target / "versions.json").is_file():
                raise SystemExit("Refusing to replace an unmanaged static/vendor directory")
            target.rename(root / "previous")
        try:
            bundle.rename(target)
        except OSError:
            if (root / "previous").exists():
                (root / "previous").rename(target)
            raise


if __name__ == "__main__":
    main()
