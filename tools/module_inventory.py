#!/usr/bin/env python3
"""Inventory the legacy chat modules without loading all sources into context.

Examples:
    python tools/module_inventory.py index ../chat-php-spb-ru-04/modules --out docs/modules
    python tools/module_inventory.py list ../chat-php-spb-ru-04/modules
    python tools/module_inventory.py show ../chat-php-spb-ru-04/modules 24
    python tools/module_inventory.py grep ../chat-php-spb-ru-04/modules "frame_more"
"""

from __future__ import annotations

import argparse
import collections
import json
import re
import sys
from pathlib import Path

TEXT_EXTENSIONS = {
    ".php", ".inc", ".js", ".html", ".htm", ".txt", ".css", ".sql",
    ".md", ".json", ".xml", ".htaccess",
}
IMAGE_EXTENSIONS = {".gif", ".jpg", ".jpeg", ".png", ".bmp", ".ico", ".webp"}
ARCHIVE_EXTENSIONS = {".rar", ".zip", ".7z", ".tar", ".gz"}
DOC_NAME_RE = re.compile(r"(readme|help|устан|инструк|прочти|реадми|install)", re.I)

HOOK_PATTERNS = {
    "admin": re.compile(r"admin\.php|admin_", re.I),
    "cmd": re.compile(r"cmd\.php", re.I),
    "chat_core": re.compile(r"chat\.php|__main\.php|__dima\.php|__other\.php", re.I),
    "frame_more": re.compile(r"frame_more", re.I),
    "frame_kbd": re.compile(r"frame_kbd", re.I),
    "frame_list": re.compile(r"frame_list", re.I),
    "frame_head": re.compile(r"frame_head", re.I),
    "frame_irc": re.compile(r"frame_irc", re.I),
    "skin": re.compile(r"skin[/\\]", re.I),
    "mysql": re.compile(r"mysql_|class\.mysql|mysqli|CREATE TABLE", re.I),
    "globals": re.compile(r"\$GLOBALS"),
    "session": re.compile(r"\$_SESSION|\$_COOKIE", re.I),
    "z_channel": re.compile(r"z-channel", re.I),
    "msgpost": re.compile(r"msgpost", re.I),
    "chat_js": re.compile(r"chat_irc_main\.js|chat_kbd\.js|chat\.js", re.I),
    "access": re.compile(r"\baccess\b|доступ", re.I),
}

TABLE_RE = re.compile(
    r"CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?[`\"'\[]?([A-Za-z0-9_]+)",
    re.I,
)
EMAIL_RE = re.compile(r"[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}")
URL_RE = re.compile(r"https?://[^\s<>\"')]+")


def configure_stdout() -> None:
    try:
        sys.stdout.reconfigure(encoding="utf-8")
        sys.stderr.reconfigure(encoding="utf-8")
    except (AttributeError, OSError):
        pass


def decode_bytes(data: bytes) -> str:
    if data.startswith((b"\xff\xfe", b"\xfe\xff")):
        try:
            return data.decode("utf-16")
        except UnicodeDecodeError:
            pass
    for encoding in ("utf-8-sig", "utf-8", "cp1251"):
        try:
            return data.decode(encoding)
        except UnicodeDecodeError:
            continue
    return data.decode("utf-8", "replace")


def clean_text(text: str) -> str:
    text = re.sub(r"(?is)<script\b.*?</script>|<style\b.*?</style>", " ", text)
    text = re.sub(r"(?is)<[^>]+>", " ", text)
    text = (
        text.replace("&nbsp;", " ")
        .replace("&quot;", '"')
        .replace("&amp;", "&")
        .replace("&lt;", "<")
        .replace("&gt;", ">")
    )
    return re.sub(r"\s+", " ", text).strip()


def excerpt(text: str, limit: int = 900) -> str:
    compact = clean_text(text)
    if len(compact) <= limit:
        return compact
    return compact[: limit - 1].rstrip() + "…"


def strip_doc_boilerplate(text: str) -> str:
    kept = []
    for line in text.splitlines():
        stripped = line.strip()
        if not stripped:
            kept.append(line)
            continue
        if re.fullmatch(r"[/#=\-*_]{5,}", stripped):
            continue
        if "php-spb.3dn.ru" in stripped.lower():
            continue
        if "архив был скачан" in stripped.lower():
            continue
        kept.append(line)
    return "\n".join(kept).strip()


def human_size(value: int) -> str:
    if value >= 1024 * 1024:
        return f"{value / (1024 * 1024):.2f} МБ"
    if value >= 1024:
        return f"{value / 1024:.1f} КБ"
    return f"{value} Б"


def read_text_file(path: Path) -> str:
    try:
        return decode_bytes(path.read_bytes())
    except OSError:
        return ""


def is_text_file(path: Path) -> bool:
    return path.suffix.lower() in TEXT_EXTENSIONS or path.name.lower() == ".htaccess"


def module_identity(directory: Path) -> tuple[str, str]:
    match = re.match(r"^(\d+)\s+(.+)$", directory.name)
    if match:
        return match.group(1), match.group(2).strip()
    return "", directory.name


def scan_module(directory: Path) -> dict[str, object]:
    files = sorted(
        (path for path in directory.rglob("*") if path.is_file()),
        key=lambda path: path.relative_to(directory).as_posix().lower(),
    )
    extensions = collections.Counter(path.suffix.lower() or "(без расширения)" for path in files)
    text_files = []
    code_files = []
    doc_files = []
    documents = []
    tables: set[str] = set()
    emails: set[str] = set()
    urls: set[str] = set()
    hook_counts: collections.Counter[str] = collections.Counter()
    license_names: set[str] = set()

    for path in files:
        if not is_text_file(path):
            continue
        text = read_text_file(path)
        if not text:
            continue
        rel = path.relative_to(directory).as_posix()
        text_files.append(rel)
        if path.suffix.lower() in {".php", ".inc", ".js", ".html", ".htm", ".css"} or path.name.lower() == ".htaccess":
            code_files.append(rel)
        for table in TABLE_RE.findall(text):
            tables.add(table)
        emails.update(EMAIL_RE.findall(text))
        urls.update(URL_RE.findall(text))
        suffix = path.suffix.lower()
        is_doc = (
            suffix in {".txt", ".md"}
            or (suffix in {".html", ".htm"} and bool(DOC_NAME_RE.search(path.name)))
        )
        if is_doc:
            doc_files.append(rel)
            cleaned = strip_doc_boilerplate(text)
            meaningful_length = len(clean_text(cleaned))
            title = ""
            title_match = re.search(r"(?is)<title[^>]*>(.*?)</title>", text)
            if title_match:
                title = clean_text(title_match.group(1))
            if not title:
                title_match = re.search(r"(?m)^\s*#+\s*(.+)$", cleaned)
                if title_match:
                    title = clean_text(title_match.group(1))
            if not title:
                for line in cleaned.splitlines():
                    line = clean_text(line)
                    if line:
                        title = line[:160]
                        break
            lower_name = path.name.lower()
            if "readme" in lower_name:
                priority = 0
            elif "устан" in lower_name or "install" in lower_name:
                priority = 1
            elif "help" in lower_name:
                priority = 2
            else:
                priority = 3
            documents.append({
                "path": rel,
                "title": title,
                "excerpt": excerpt(cleaned, 700) if meaningful_length else "",
                "priority": priority,
                "meaningful_length": meaningful_length,
            })
        for name, pattern in HOOK_PATTERNS.items():
            hook_counts[name] += len(pattern.findall(text))
        lower = text.lower()
        if "gnu general public license" in lower or "gpl-2.0" in lower or "gpl v2" in lower:
            license_names.add("GPL")
        if "mit license" in lower:
            license_names.add("MIT")

    documents.sort(key=lambda item: (item["priority"], len(Path(item["path"]).parts), item["path"].lower()))
    named_documents = [
        item for item in documents
        if item["priority"] <= 2 and item["meaningful_length"] > 0
    ]
    meaningful_documents = [item for item in documents if item["meaningful_length"] > 0]
    primary_document = max(
        named_documents or meaningful_documents,
        key=lambda item: (item["meaningful_length"], -item["priority"]),
        default=None,
    )
    module_id, name = module_identity(directory)
    counts = {
        "php": extensions.get(".php", 0) + extensions.get(".inc", 0),
        "js": extensions.get(".js", 0),
        "html": extensions.get(".html", 0) + extensions.get(".htm", 0),
        "text": sum(count for ext, count in extensions.items() if ext in {".txt", ".md"}),
        "images": sum(count for ext, count in extensions.items() if ext in IMAGE_EXTENSIONS),
        "archives": sum(count for ext, count in extensions.items() if ext in ARCHIVE_EXTENSIONS),
    }
    flags = {
        "mysql": hook_counts["mysql"] > 0,
        "admin": hook_counts["admin"] > 0 or any("admin" in rel.lower() for rel in code_files),
        "skin": hook_counts["skin"] > 0 or counts["html"] > 0,
        "images": counts["images"] > 0,
        "archive": counts["archives"] > 0,
        "gpl": "GPL" in license_names,
    }
    docs_excerpt = primary_document["excerpt"] if primary_document else ""
    return {
        "id": module_id,
        "name": name,
        "path": directory.name,
        "files": len(files),
        "total_bytes": sum(path.stat().st_size for path in files),
        "languages": dict(sorted(extensions.items(), key=lambda item: (-item[1], item[0]))),
        "counts": counts,
        "flags": flags,
        "license": sorted(license_names),
        "documents": documents,
        "primary_document": primary_document["path"] if primary_document else "",
        "doc_files": doc_files,
        "code_files": code_files,
        "text_file_count": len(text_files),
        "tables": sorted(tables),
        "hooks": dict(sorted(hook_counts.items())),
        "emails": sorted(emails),
        "urls": sorted(urls),
        "summary": docs_excerpt[:420] if primary_document else "",
    }


def scan_modules(modules_dir: Path) -> dict[str, object]:
    modules = [
        scan_module(directory)
        for directory in sorted(
            (child for child in modules_dir.iterdir() if child.is_dir()),
            key=lambda child: (module_identity(child)[0] or "zz", child.name.lower()),
        )
    ]
    return {
        "source": str(modules_dir),
        "module_count": len(modules),
        "file_count": sum(module["files"] for module in modules),
        "modules": modules,
    }


def markdown_cell(value: object) -> str:
    return str(value).replace("|", "\\|").replace("\n", " ")


def write_inventory(index: dict[str, object], out_dir: Path) -> None:
    out_dir.mkdir(parents=True, exist_ok=True)
    (out_dir / "index.json").write_text(
        json.dumps(index, ensure_ascii=False, indent=2) + "\n",
        encoding="utf-8",
        newline="\n",
    )
    modules = index["modules"]
    lines = [
        "# Каталог legacy-модулей",
        "",
        f"Источник: `{index['source']}`",
        f"Модулей: **{index['module_count']}**, файлов: **{index['file_count']}**.",
        "",
        "Файл сгенерирован `tools/module_inventory.py`. Это индекс для отбора",
        "модулей, а не инструкция по установке: старые версии PHP/MySQL и",
        "фреймовый интерфейс требуют отдельной адаптации под Go-чат.",
        "",
        "## Сводка",
        "",
        "| № | Модуль | Файлов | PHP/JS/HTML | MySQL | Админка | GPL |",
        "|---|---|---:|---:|---|---|---|",
    ]
    for module in modules:
        counts = module["counts"]
        flags = module["flags"]
        module_id = module["id"] or "—"
        lines.append(
            f"| {module_id} | {markdown_cell(module['name'])} | {module['files']} | "
            f"{counts['php']}/{counts['js']}/{counts['html']} | "
            f"{'да' if flags['mysql'] else '—'} | "
            f"{'да' if flags['admin'] else '—'} | "
            f"{'да' if flags['gpl'] else '—'} |"
        )
    lines.extend(["", "## Карточки", ""])
    for module in modules:
        module_id = module["id"] or "—"
        lines.extend([
            f"### {module_id}. {module['name']}",
            "",
            f"- Файлов: **{module['files']}**, объём: **{human_size(module['total_bytes'])}**.",
            f"- Состав: PHP `{module['counts']['php']}`, JS `{module['counts']['js']}`, "
            f"HTML `{module['counts']['html']}`, картинок `{module['counts']['images']}`.",
            f"- Признаки: MySQL {'да' if module['flags']['mysql'] else '—'}, "
            f"админка {'да' if module['flags']['admin'] else '—'}, "
            f"skin/HTML {'да' if module['flags']['skin'] else '—'}, "
            f"лицензия {', '.join(module['license']) or 'не указана'}.",
            f"- Документы: {', '.join(module['doc_files']) if module['doc_files'] else '—'}.",
            f"- Таблицы БД: {', '.join(module['tables']) if module['tables'] else '—'}.",
            f"- Точки входа/файлы: {', '.join(module['code_files'][:12]) or '—'}.",
        ])
        hooks = {name: count for name, count in module["hooks"].items() if count}
        if hooks:
            lines.append(
                "- Упоминания движка: "
                + ", ".join(f"`{name}`×{count}" for name, count in hooks.items())
                + "."
            )
        if module["documents"]:
            ordered = sorted(
                module["documents"],
                key=lambda item: (
                    item["path"] != module["primary_document"],
                    -item["meaningful_length"],
                    item["priority"],
                    item["path"],
                ),
            )
            shown = 0
            for document in ordered:
                if not document["excerpt"]:
                    continue
                lines.append(
                    f"- Документ `{document['path']}`: {document['excerpt'][:500]}"
                )
                shown += 1
                if shown >= 2:
                    break
        if module["emails"] or module["urls"]:
            bits = []
            if module["emails"]:
                bits.append("mail: " + ", ".join(module["emails"][:4]))
            if module["urls"]:
                bits.append("url: " + ", ".join(module["urls"][:3]))
            lines.append("- Контакты: " + "; ".join(bits) + ".")
        lines.append("")
    (out_dir / "INVENTORY.md").write_text(
        "\n".join(line.rstrip() for line in lines) + "\n",
        encoding="utf-8",
        newline="\n",
    )


def grep_modules(modules_dir: Path, pattern: str, limit: int, context: int) -> int:
    regex = re.compile(pattern, re.I)
    matches = 0
    for directory in sorted(path for path in modules_dir.iterdir() if path.is_dir()):
        for path in sorted(directory.rglob("*")):
            if not path.is_file() or not is_text_file(path):
                continue
            text = read_text_file(path)
            if not text:
                continue
            lines = text.splitlines()
            for line_number, line in enumerate(lines, 1):
                if not regex.search(line):
                    continue
                start = max(0, line_number - 1 - context)
                end = min(len(lines), line_number + context)
                print(f"--- {directory.name}/{path.relative_to(directory).as_posix()}:{line_number} ---")
                for index in range(start, end):
                    marker = ">" if index == line_number - 1 else " "
                    print(f"{marker} {lines[index].strip()}")
                matches += 1
                if matches >= limit:
                    print(f"\nОстановлено по лимиту: {limit} совпадений.")
                    return 0
    if not matches:
        print("Совпадений нет.")
    return 0


def main() -> int:
    configure_stdout()
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    subparsers = parser.add_subparsers(dest="command", required=True)

    index_parser = subparsers.add_parser("index", help="scan all modules and write JSON/Markdown")
    index_parser.add_argument("modules_dir", type=Path)
    index_parser.add_argument("--out", type=Path, default=Path("docs/modules"))

    list_parser = subparsers.add_parser("list", help="print a compact table")
    list_parser.add_argument("modules_dir", type=Path)

    show_parser = subparsers.add_parser("show", help="show one module in detail")
    show_parser.add_argument("modules_dir", type=Path)
    show_parser.add_argument("module_id")
    show_parser.add_argument("--json", action="store_true")

    grep_parser = subparsers.add_parser("grep", help="search text inside modules")
    grep_parser.add_argument("modules_dir", type=Path)
    grep_parser.add_argument("pattern")
    grep_parser.add_argument("--limit", type=int, default=80)
    grep_parser.add_argument("--context", type=int, default=2)

    cat_parser = subparsers.add_parser("cat", help="print one text file from modules")
    cat_parser.add_argument("modules_dir", type=Path)
    cat_parser.add_argument("file", help="path relative to modules_dir")
    cat_parser.add_argument("--start", type=int, default=1, help="first line (1-based)")
    cat_parser.add_argument("--limit", type=int, default=400, help="maximum lines")
    cat_parser.add_argument("--numbered", action="store_true", help="prefix lines with numbers")

    args = parser.parse_args()
    modules_dir = args.modules_dir.resolve()
    if not modules_dir.is_dir():
        print(f"Каталог не найден: {modules_dir}", file=sys.stderr)
        return 2

    if args.command == "index":
        index = scan_modules(modules_dir)
        write_inventory(index, args.out)
        print(f"Записано: {args.out / 'index.json'}, {args.out / 'INVENTORY.md'}")
        return 0

    if args.command == "list":
        index = scan_modules(modules_dir)
        print(f"{'№':>3}  {'Модуль':<32}  {'Файлы':>5}  {'PHP':>4}  {'JS':>3}  {'HTML':>4}  {'MySQL':>5}  {'Админка':>7}")
        for module in index["modules"]:
            print(
                f"{module['id'] or '—':>3}  {module['name'][:32]:<32}  "
                f"{module['files']:>5}  {module['counts']['php']:>4}  "
                f"{module['counts']['js']:>3}  {module['counts']['html']:>4}  "
                f"{'да' if module['flags']['mysql'] else '—':>5}  "
                f"{'да' if module['flags']['admin'] else '—':>7}"
            )
        return 0

    if args.command == "show":
        index = scan_modules(modules_dir)
        module = next(
            (item for item in index["modules"] if item["id"] == args.module_id or item["path"] == args.module_id),
            None,
        )
        if not module:
            print(f"Модуль не найден: {args.module_id}", file=sys.stderr)
            return 2
        if args.json:
            print(json.dumps(module, ensure_ascii=False, indent=2))
            return 0
        print(f"# {module['id'] or '—'}. {module['name']}")
        print(f"Файлов: {module['files']}; объём: {human_size(module['total_bytes'])}")
        print(f"Состав: {module['languages']}")
        print(f"Флаги: {module['flags']}; лицензия: {module['license'] or 'не указана'}")
        print(f"Файлы: {', '.join(module['code_files']) or '—'}")
        print(f"Таблицы: {', '.join(module['tables']) or '—'}")
        print(f"Хуки: {module['hooks']}")
        ordered = sorted(
            module["documents"],
            key=lambda item: (
                item["path"] != module["primary_document"],
                -item["meaningful_length"],
                item["priority"],
                item["path"],
            ),
        )
        for document in ordered:
            if not document["excerpt"]:
                continue
            print(f"\n--- {document['path']} ---\n{document['excerpt']}")
        return 0

    if args.command == "grep":
        return grep_modules(modules_dir, args.pattern, args.limit, args.context)

    if args.command == "cat":
        path = (modules_dir / args.file).resolve()
        try:
            path.relative_to(modules_dir)
        except ValueError:
            print("Файл вне каталога модулей.", file=sys.stderr)
            return 2
        if not path.is_file():
            print(f"Файл не найден: {path}", file=sys.stderr)
            return 2
        text = read_text_file(path)
        lines = text.splitlines()
        start = max(0, args.start - 1)
        end = min(len(lines), start + args.limit)
        for number, line in enumerate(lines[start:end], start + 1):
            print(f"{number:4d} {line}" if args.numbered else line)
        if len(lines) > end:
            print(f"\n… ещё {len(lines) - end} строк(и)")
        return 0

    return 2


if __name__ == "__main__":
    raise SystemExit(main())
