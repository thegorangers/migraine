# UP

* Запросить файл настроек migraine.yaml (по умолчанию)
* 

```mermaid
---
config:
  theme: neo-dark
  look: neo
---
flowchart TD
%% MIG_DIR@{ shape: lin-cyl, label: "migrations" }
MIG_REV[("migraine_revisions")]
REVISIONS{Is it?}

    START(["Start"]) -- SELECT STRATEGY --> STRATEGY_MIG["migraine"] & STRATEGY_OTHER["other"]
    STRATEGY_MIG -- SELECT MODE --> MODE_CS["change-set"] & MODE_P["plain"]
    MODE_CS["change-set"] & MODE_P["plain"] -- WALK DIRECTORY --> MIG_DIR
    MIG_DIR -- CHECK FILE HASH --> MIG_DIR
    MODE_CS["change-set"] & MODE_P["plain"] -- WALK DIRECTORY --> MIG_REV
    MIG_DIR & MIG_REV -- CHECK HASH & DIFF --> REVISIONS
    REVISIONS{Is it?}
```
