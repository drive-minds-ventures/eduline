"""Export dashboards that ask for a data source when imported into Grafana Cloud."""

import argparse
import json
import re
from pathlib import Path


def use_cloud_source(value):
    if isinstance(value, dict):
        return {
            key: "${DS_PROMETHEUS}"
            if key == "uid" and item == "eduline-prometheus"
            else use_cloud_source(item)
            for key, item in value.items()
        }
    if isinstance(value, list):
        return [use_cloud_source(item) for item in value]
    return value


def production_query(expression):
    return re.sub(r'\{((?:job|alertstate)=)', r'{environment="production",\1', expression)


def configure_production(dashboard):
    dashboard["tags"].append("production")
    dashboard["description"] += " Live production metrics."
    dashboard.setdefault("links", []).append({
        "title": "API traces",
        "type": "link",
        "url": "/d/eduline-api-traces/eduline-api-traces",
        "includeVars": False,
        "keepTime": True,
    })
    for panel in dashboard["panels"]:
        for target in panel["targets"]:
            target["expr"] = production_query(target["expr"])
    for variable in dashboard.get("templating", {}).get("list", []):
        variable["definition"] = production_query(variable["definition"])
        variable["query"]["query"] = production_query(variable["query"]["query"])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    args.output.mkdir(parents=True, exist_ok=True)
    sources = Path(__file__).resolve().parent / "dashboards"
    for path in sorted(sources.glob("*.json")):
        dashboard = use_cloud_source(json.loads(path.read_text()))
        configure_production(dashboard)
        dashboard.update(
            id=None,
            editable=True,
            __inputs=[{
                "name": "DS_PROMETHEUS",
                "label": "Grafana Cloud Prometheus",
                "description": "Select the stack's Grafana Cloud Prometheus data source.",
                "type": "datasource",
                "pluginId": "prometheus",
                "pluginName": "Prometheus",
            }],
        )
        output = args.output / path.name
        output.write_text(json.dumps(dashboard, indent=2, ensure_ascii=False) + "\n")
        print(output)


if __name__ == "__main__":
    main()
