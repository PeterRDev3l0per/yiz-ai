#!/usr/bin/env python3
"""Crea una carpeta personal inventada para ver y fotografiar el panel sin datos reales.

    scripts/demo.py /tmp/demo
    HOME=/tmp/demo YIZ_AI_PANEL_PORT=7800 yiz-ai panel serve

    scripts/demo.py /tmp/demo avanza   # hace que pase algo mientras el panel está abierto

Las sesiones de mentira viven lo que dure el panel que apunte a esa carpeta.
"""
import json
import os
import sqlite3
import subprocess
import sys
import time
from datetime import datetime, timedelta, timezone
from pathlib import Path

HOME = Path(sys.argv[1]).resolve()
NOW = datetime.now(timezone.utc)
TASKS = {
    "cafeteria": {
        "pago-con-tarjeta": ("Pago con tarjeta", "Cobrar en el mostrador y en línea con la misma terminal", 5, [
            "Definir los estados de un cobro", "Conectar la terminal", "Guardar el recibo", "Reintentar un cobro sin duplicarlo",
            "Pantalla de cobro", "Devoluciones parciales", "Corte de caja del día"]),
        "menu-de-temporada": ("Menú de temporada", "Cambiar precios y fotos sin publicar otra versión", 4, [
            "Modelo de temporadas", "Editor de precios", "Fotos ligeras", "Vista previa"]),
    },
    "reservas": {
        "lista-de-espera": ("Lista de espera", "Avisar al siguiente cliente cuando se libera una mesa", 2, [
            "Reglas de la lista", "Aviso por mensaje", "Tiempo límite para confirmar", "Panel del anfitrión", "Pruebas con el salón lleno"]),
    },
    "facturas": {
        "cierre-mensual": ("Cierre mensual", "Un solo botón para cerrar el mes y avisar qué falta", 3, [
            "Juntar los movimientos", "Detectar facturas faltantes", "Resumen por cliente", "Exportar para contabilidad"]),
    },
}
BACKLOG = {
    "cafeteria": ["Tarjeta de lealtad: un café gratis cada diez", "Modo sin internet: seguir cobrando si se cae la red"],
    "reservas": ["Mapa del salón: arrastrar mesas para acomodar grupos"],
    "facturas": ["Recordatorios de pago: avisar tres días antes de que venza"],
}
MEMORIES = {
    "cafeteria": """decision|El cobro se confirma con la terminal, no con la pantalla
decision|Los precios se guardan en centavos enteros
bugfix|El doble toque en Cobrar creaba dos recibos
preference|Los botones dicen lo que hacen: Cobrar, no Aceptar
pattern|Cada cobro lleva una llave para no repetirse
discovery|La terminal tarda hasta 9 segundos con tarjeta de chip
decision|El corte de caja lo cierra una persona, nunca solo
bugfix|La propina se sumaba después del impuesto
config|Las fotos del menú se sirven en tres tamaños
discovery|El 70% de los pedidos entra entre 8 y 10
pattern|Los errores de red se muestran junto al botón
session_summary|Quedó listo el recibo por correo
decision|El menú de temporada tiene fecha de inicio y de fin
preference|Nada de ventanas emergentes en el mostrador
bugfix|El reloj de la tableta atrasaba los pedidos""",
    "reservas": """decision|Una mesa se aparta 15 minutos y luego se libera
discovery|Los grupos de más de 8 llaman por teléfono
bugfix|El horario de verano movía las reservas una hora
pattern|Todo aviso al cliente se puede cancelar
decision|La lista de espera respeta el orden de llegada
preference|Las horas se muestran como 7:30 pm
config|Los avisos salen por mensaje y no por correo
bugfix|Dos anfitriones podían dar la misma mesa
discovery|Los viernes se cancela una de cada cinco
decision|El anfitrión puede saltarse la lista, pero queda anotado
pattern|Los turnos se calculan en el servidor
session_summary|La lista de espera ya avisa al siguiente
preference|El salón se dibuja como se ve desde la entrada
discovery|La tableta pierde señal junto a la cocina""",
    "facturas": """decision|Un mes cerrado no se edita: se corrige con otro movimiento
bugfix|El redondeo dejaba un centavo de diferencia
pattern|Cada factura guarda quién la cambió y cuándo
discovery|Tres clientes piden la factura en PDF y en XML
config|El folio lleva el año al principio
decision|Las facturas faltantes se avisan antes del cierre
preference|Los montos van alineados a la derecha
bugfix|Una factura cancelada seguía sumando en el total
discovery|El cierre manual tomaba dos horas
pattern|Los reportes se generan una vez y se guardan
decision|Contabilidad recibe un solo archivo por mes
session_summary|El resumen por cliente quedó probado
preference|Los avisos dicen qué falta y dónde arreglarlo
config|El cierre corre el día 1 a las 6 am""",
}
DETAIL = "Qué: {t}.\nPor qué: lo pidió quien atiende todos los días, y se midió antes de cambiarlo.\nDónde: módulo de {p}."


def write(path, text):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8")


def sheet(project, name, done):
    title, goal, _, steps = TASKS[project][name]
    lines = [f"- [{'x' if i < done else ' '}] T{i + 1} {s}. Inline." for i, s in enumerate(steps)]
    write(HOME / "Proyectos" / project / "odd/tasks" / f"{name}.md",
          f"# {title}\n\nObjective: {goal}. Branch `feature/{name}`.\nPanel: {title}\n\n## Tasks\n\n" + "\n".join(lines) + "\n")


def session(number, sid, project, name, branch, status, tokens, steps, ask="", minutes=1):
    cwd = str(HOME / "Proyectos" / project)
    at = NOW - timedelta(minutes=minutes)
    write(HOME / ".claude/sessions" / f"{number}.json", json.dumps({
        "pid": 1, "sessionId": sid, "cwd": cwd, "name": name, "kind": "bg", "status": status, "statusUpdatedAt": int(at.timestamp() * 1000),
        "bridgeSessionId": f"session_demo{number}"}))
    write(HOME / ".claude/jobs" / sid / "state.json", json.dumps({
        "sessionId": sid, "cwd": cwd, "name": name, "state": "blocked" if ask else "working", "needs": ask, "updatedAt": at.isoformat()}))
    blocks = [{"type": "tool_use", "name": "Bash", "input": {"description": s}} for s in steps]
    write(HOME / ".claude/projects" / "".join(c if c.isascii() and c.isalnum() else "-" for c in cwd) / f"{sid}.jsonl", json.dumps({
        "type": "assistant", "cwd": cwd, "gitBranch": branch, "timestamp": at.isoformat(),
        "message": {"model": "claude-opus-5-6", "usage": {"input_tokens": tokens}, "content": blocks}}) + "\n")


def antigravity(project, steps, ask=""):
    """El aviso que Antigravity deja para el panel."""
    at = datetime.now(timezone.utc).isoformat()
    write(HOME / ".yiz-ai/panel/antigravity/cierre.json", json.dumps({
        "app": "antigravity", "folder": str(HOME / "Proyectos" / project), "state": "trabaja", "ask": ask, "steps": steps[::-1], "since": at, "at": at}))


def usage(five, week):
    write(HOME / ".yiz-ai/panel/status/cobros.json", json.dumps({
        "model": "Opus 5.6", "tokens": 186000, "context": 46.5, "at": NOW.isoformat(), "usage": {
            "five_hour": {"used": five, "resets_at": (NOW + timedelta(hours=2, minutes=10)).isoformat()},
            "seven_day": {"used": week, "resets_at": (NOW + timedelta(days=4)).isoformat()}, "at": NOW.isoformat()}}))


def brain(*args):
    env = {**os.environ, "HOME": str(HOME), "YIZ_BRAIN_DATA_DIR": str(HOME / ".yiz-brain")}
    subprocess.run([os.environ.get("YIZ_BRAIN", "yiz-brain"), *args], env=env, check=True, stdout=subprocess.DEVNULL, cwd=HOME)


def save(project, kind, title):
    brain("save", title, DETAIL.format(t=title, p=project), "--type", kind, "--project", project)


def create():
    if HOME.exists() and any(HOME.iterdir()):
        sys.exit(f"{HOME} no está vacía")
    for project, sheets in TASKS.items():
        for name, (_, _, done, _) in sheets.items():
            sheet(project, name, done)
        write(HOME / "Proyectos" / project / "odd/backlog.md", "".join(f"- [ ] {idea}\n" for idea in BACKLOG[project]))
    session(1, "cobros", "cafeteria", "cobros", "feature/pago-con-tarjeta", "busy", 186000,
            ["Lee el contrato de la terminal", "Escribe la prueba de devoluciones", "Corre las pruebas de cobro"])
    session(2, "salon", "reservas", "salon", "feature/lista-de-espera", "idle", 92000,
            ["Compara dos formas de avisar", "Prueba el aviso por mensaje"], "¿Cuánto tiempo le damos al cliente para confirmar: 5 o 10 minutos?", 4)
    subprocess.run(["git", "init", "-q", "-b", "feature/cierre-mensual", HOME / "Proyectos/facturas"], check=True)
    antigravity("facturas", ["Revisa los totales de noviembre", "Arma el archivo para contabilidad"])
    write(HOME / ".claude/settings.json", json.dumps({"autoCompactWindow": 400000}))
    write(HOME / ".yiz-ai/state.json", json.dumps({"installed_agents": ["claude-code"]}))
    usage(38, 21)
    for project, text in reversed(MEMORIES.items()):
        for line in text.splitlines():
            save(project, *line.split("|", 1))
    link()


def link():
    """Une memorias cercanas del mismo proyecto, como lo haría una sesión."""
    db = sqlite3.connect(HOME / ".yiz-brain/yiz-brain.db")
    for project in MEMORIES:
        ids = [r[0] for r in db.execute("SELECT sync_id FROM observations WHERE project = ? ORDER BY id", (project,))]
        for a, b in [(0, 4), (0, 6), (1, 7), (2, 4), (3, 13), (5, 10), (6, 12), (8, 9)]:
            db.execute("INSERT INTO memory_relations (sync_id, source_id, target_id, relation, judgment_status) VALUES (?, ?, ?, 'related', 'judged')",
                       (f"demo-{project}-{a}-{b}", ids[a], ids[b]))
    db.commit()


def advance():
    """Una escena corta: se termina una tarea, se guarda una memoria y alguien pregunta."""
    sheet("cafeteria", "pago-con-tarjeta", 6)
    session(1, "cobros", "cafeteria", "cobros", "feature/pago-con-tarjeta", "busy", 193000,
            ["Escribe la prueba de devoluciones", "Corre las pruebas de cobro", "Arma el corte de caja del día"])
    time.sleep(3)
    save("cafeteria", "decision", "Una devolución parcial conserva el recibo original")
    time.sleep(3)
    sheet("facturas", "cierre-mensual", 4)
    antigravity("facturas", ["Arma el archivo para contabilidad", "Limpia el cierre de prueba"], "Esto borra archivos.")
    usage(39, 21)


advance() if sys.argv[2:] == ["avanza"] else create()
