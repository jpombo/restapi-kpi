# Modelo de Dados: Sugestão de Tarefas via Ollama (006-kpi-tasks-ollama)

- **Data**: 25/11/2026
- **Base**: `spec.md` (FRs) + `research.md` (R2, R3, R5, R8)
- **Fonte de verdade do DDL**: `scripts/schema.sql` (atualizado na mesma mudança — Constituição II)

---

## Entidade nova: Tarefa

Ação sugerida pela IA a partir das metas de um KPI — **lista plana por KPI** (sem vínculo individual com metas), **snapshot imutável** (sem ciclo de vida).

### Tabela `tarefa`

| Coluna | Tipo | Restrições | Observação |
|--------|------|------------|------------|
| `id` | `INT UNSIGNED` | PK, AUTO_INCREMENT | identificador técnico |
| `kpi_id` | `INT UNSIGNED` | NOT NULL, FK → `kpi(id)` `ON UPDATE CASCADE` `ON DELETE RESTRICT` | vínculo com o KPI; RESTRICT bloqueia exclusão do KPI com tarefas |
| `titulo` | `VARCHAR(255)` | NOT NULL | vindo do Ollama (`titulo`), não vazio |
| `descricao` | `VARCHAR(500)` | NOT NULL, `UNIQUE (kpi_id, descricao)` | **identidade lógica da tarefa** (dedup decidido em 25/11/2026) |
| `data_criacao` | `DATETIME` | NOT NULL, DEFAULT `CURRENT_TIMESTAMP` | snapshot imutável — nunca atualizada |

Índices: `idx_tarefa_kpi (kpi_id)` + `uq_tarefa_kpi_descricao (kpi_id, descricao)`.

**Por que `VARCHAR(500)`**: `utf8mb4` → 500×4 = 2000 bytes + 4 (kpi_id) = 2004 < 3072 bytes (limite da chave única InnoDB) — permite igualdade **exata** em chave única (R2); `TEXT` exigiria prefixo e não garantiria igualdade completa.

### Regras de validação (camada de aplicação, antes de qualquer persistência)

1. `titulo` e `descricao` obrigatórios e não vazios após o parse do JSON do Ollama (R1).
2. Comprimento: `titulo ≤ 255`, `descricao ≤ 500` — excedentes truncam com descarte da tarefa? **Não**: excedente = falha da etapa (JSON válido porém fora do contrato), retratada como falha de geração (nunca linha truncada).
3. Dedup em duas camadas (R2): filtro em memória (existentes do KPI + intra-resposta, primeira ocorrência vence) **e** chave única como garantia final.
4. Persistência **atômica**: todas as tarefas da etapa em uma transação — ou todas ou nenhuma (Constituição V: nunca linha parcialmente gravada).

## Alterações em entidades existentes

### `kpi` (sem alteração de DDL)

- `status` (`VARCHAR(20)`): ganha o valor transitório **`GERANDO_TAREFAS`** (15 caracteres — cabe na coluna atual). Valores passam a ser: `CRIADO` | `Gerando Metas` | `Falha Metas` | `Gerando Requisitos` | `Falha Requisitos` | `GERANDO_TAREFAS` | `PROCESSADO`.
- `ultimo_erro` (`TEXT`): em falha da etapa TAREFA recebe o motivo em PT-BR — exposto como `erro_processamento` na consulta (campo já existente, FR-010).
- **Trava única não é coluna**: derivada de `EXISTS (SELECT 1 FROM tarefa WHERE kpi_id = ?)` (R3).

### `trabalho_geracao` (sem alteração de DDL)

- `tipo` (`VARCHAR(10)`): ganha o valor **`'TAREFA'`** (6 caracteres — cabe na coluna atual).
- `origem`: sempre `'MANUAL'` (só o endpoint enfileira; não há geração automática de tarefas).
- Snapshot (`objetivo`/`tipo_meta`/`periodicidade`/`tecnico`/`naotecnico`): **nulos** para `TAREFA` — os inputs (metas) são lidos na execução.
- Demais colunas (`status`, `tentativas_falha`, `ultimo_erro`, `data_ultima_tentativa`) reutilizam a política existente de retry/cooldown (R4).

## Relacionamentos

```text
indicador 1 ──── N kpi 1 ──── N tarefa          (sem vínculo tarefa ↔ meta — lista plana)
                     │
                     └── 1 ──── N trabalho_geracao (tipos: META | REQUISITO | TAREFA)
                     └── 1 ──── N meta           (entrada da geração de tarefas)
                     └── 1 ──── N requisito_kpi
```

## Transições de estado

### KPI — ciclo de vida da geração de tarefas

```text
                    (aceite do endpoint: valida pré-condições → grava status → enfileira)
   PROCESSADO ──────────────────────────────────────────────────► GERANDO_TAREFAS
        ▲                                                                │
        │                     sucesso: persiste tarefas + trabalho        │
        │                     CONCLUIDO (mesma transação)                 │
        ├────────────────────────────────────────────────────────────────┤
        │                                                                │
        │                     falha: 0 tarefas (rollback),               │
        │                     trabalho → FALHA (cooldown),               │
        │                     kpi.ultimo_erro = motivo PT-BR             │
        └────────────────────────────────────────────────────────────────┘
```

- Retentativa: `trabalho_geracao` em `FALHA` é reprocessado por cooldown (15 min até 5 tentativas, depois 24 h) — elegível **mesmo com `kpi.status = PROCESSADO`** (`ElegivelTrabalho` consulta o trabalho, não o KPI); a nova tentativa reprojeta `GERANDO_TAREFAS`.
- Janela de aceite: entre o aceite (status `GERANDO_TAREFAS`) e o início da etapa `TAREFA`, a fila única pode executar outra etapa do mesmo KPI e projetar transitoriamente seu próprio status (ex.: `"Gerando Requisitos"`) — conforme spec FR-003; `IniciarEtapa` (re)projeta `GERANDO_TAREFAS` quando a etapa `TAREFA` começa.
- Pré-condições de aceite (todas → 409, R6): sem metas · trava ativa (`EXISTS tarefa`) · `GERANDO_TAREFAS`/claim ocupado · cooldown de `TAREFA` ativo.
- Interações: `resetMetas=true` com tarefas → 409; outras gerações para o mesmo KPI durante `GERANDO_TAREFAS` → 409 (claim); exclusão do KPI com tarefas → bloqueada pela FK `RESTRICT`.

### `trabalho_geracao` tipo `TAREFA`

```text
PENDENTE ──► EM_PROCESSAMENTO ──► CONCLUIDO        (sucesso → KPI PROCESSADO, tarefas gravadas)
    │               │
    │               └──► FALHA (cooldown; 0 tarefas; kpi.ultimo_erro) ──► retentativa
    └── (retomada: EM_PROCESSAMENTO interrompido é re-enfileirado no start)
```

Elegibilidade (espelhe de `temMetaAberta`, R4): `TAREFA` só é elegível quando **não** existe trabalho `META` aberto (PENDENTE/EM_PROCESSAMENTO/FALHA) do mesmo KPI; trabalho `REQUISITO` aberto **não** bloqueia a etapa de tarefas (FR-002 já barra metas não finais no endpoint).

## Volume esperado (PoC)

- Dezenas de KPIs; dezenas de tarefas por KPI (uma geração por KPI — trava única); `descricao` típica 50–300 chars; sem necessidade de paginação (lista completa no GET por ID).
