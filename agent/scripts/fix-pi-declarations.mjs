import { readdirSync, readFileSync, statSync, writeFileSync } from "node:fs"
import path from "node:path"

const packages = ["pi-agent-core", "pi-ai"]

for (const name of packages) {
  const dist = path.resolve("node_modules", "@earendil-works", name, "dist")
  for (const file of declarationFiles(dist)) {
    const source = readFileSync(file, "utf8")
    const fixed = source.replace(/(["'])((?:\.\.\/)+)src\/([^"']+)\.ts\1/g, (_, quote, _parents, target) => {
      let relative = path.relative(path.dirname(file), path.join(dist, target)).replaceAll(path.sep, "/")
      if (!relative.startsWith(".")) relative = `./${relative}`
      return `${quote}${relative}.js${quote}`
    })
    if (fixed !== source) writeFileSync(file, fixed)
  }
}

function declarationFiles(dir) {
  return readdirSync(dir).flatMap((name) => {
    const file = path.join(dir, name)
    return statSync(file).isDirectory() ? declarationFiles(file) : file.endsWith(".d.ts") ? [file] : []
  })
}
