import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";

import { parse } from "yaml";

type Catalogs = Record<string, Record<string, string>>;

const localesDir = process.env.LOCALES_DIR;
if (!localesDir) throw new Error("LOCALES_DIR must be an absolute path");

const catalogs = load(localesDir);

export function message(key: string, language: "zh" | "en"): string {
	const lang = language === "en" ? "en-US" : "zh-CN";
	return catalogs[lang]?.[key] ?? catalogs["zh-CN"]["common.internal"];
}

function load(root: string): Catalogs {
	const catalogs: Catalogs = {};
	for (const lang of readdirSync(root)) {
		const dir = path.join(root, lang);
		const flat: Record<string, string> = {};
		for (const file of readdirSync(dir)) {
			if (!file.endsWith(".yaml")) continue;
			flatten("", parse(readFileSync(path.join(dir, file), "utf8")), flat);
		}
		catalogs[lang] = flat;
	}
	return catalogs;
}

function flatten(prefix: string, value: unknown, out: Record<string, string>): void {
	if (typeof value === "string") {
		out[prefix] = value;
		return;
	}
	if (value && typeof value === "object") {
		for (const [key, child] of Object.entries(value)) {
			flatten(prefix ? `${prefix}.${key}` : key, child, out);
		}
		return;
	}
	throw new Error(`unsupported i18n value at ${prefix}`);
}
