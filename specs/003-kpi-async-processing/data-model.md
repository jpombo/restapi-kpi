# Modelo de Dados: Processamento Assíncrono de KPI e METAS

**Feature**: `003-kpi-async-processing` | **Data**: 13/11/2026
**Especificação**: [spec.md](./spec.md) | **Pesquisa**: [research.md](./research.md)

> Fonte da verdade do DDL: `scripts/schema.sql` (atualizado na mesma mudança deste design). Este documento descreve entidades, campos, regras e transições — não contém código de implementação.

## 1. Entidades

### 1.1 `kpi` (tabela existente — ALTERAÇÃO)

Atributos existentes preservados: `id`, `indicador_id`, `nome`, `descricao`, `tipo_meta`, `periodicidade`, `formula_calculo`, `unidade_medida_kpi`, `ativo`, `data_criacao` + índices/FK existentes.

**Colunas novas:**

| Coluna | Tipo | Null | Default | Descrição |
|---|---|---|---|---|
| `status` | `VARCHAR(15)` NOT NULL | não | `'CRIADO'` | Estado de processamento: `CRIADO \| PROCESSADO \| FALHA` (FR-002) |
| `tentativas_falha` | `INT UNSIGNED` NOT NULL | não | `0` | Contagem de falhas acumuladas na vida atual do registro (FR-006) |
| `ultimo_erro` | `TEXT` | sim | `NULL` | Motivo da última falha, mensagem PT-BR exposta nas consultas quando `status = FALHA` (FR-018) |
| `data_ultima_tentativa` | `DATETIME` | sim | `NULL` | Momento da última tentativa de processamento; regravado no instante da falha — base da janela de retry (Premissas: conta a partir do registro da falha mais recente) |

**Índice novo:** `idx_kpi_status_tentativa (status, tentativas_falha, data_ultima_tentativa)` — sustenta a varredura de elegíveis do agente (R10/R3).

**Regras de validação/uso:**
- `status` só aceita os três valores do domínio; escrita exclusivamente pelas transições da §2 (nenhum endpoint aceita `status` no request de criação — valor inicial é sempre o default `CRIADO`, FR-001).
- `ultimo_erro` é preenchido somente na transição para `FALHA`. Em transição para `PROCESSADO`, `ultimo_erro` é limpo para `NULL` e `tentativas_falha` é zerado (evita diagnóstico obsoleto; SC-009/SC-011 descrevem o estado vigente).
- `data_ultima_tentativa` é gravada no início de cada tentativa e **atualizada novamente** na falha (janela de 15 min/dia começa no registro da falha).

### 1.2 `meta` (sem alteração)

Conforme Q1/09/11/2026: **sem** coluna de status, sem processamento pelo agente (FR-008). Atributos e FK `kpi_id` permanecem; gravação transacional junto do KPI (FR-001/US4).

### 1.3 `requisito_kpi` (sem alteração de schema)

Mesmos campos (`kpi_id`, `tipo_requisito_id`, `codigo`, `titulo`, `descricao`, `categoria_nao_funcional_id`, `prioridade`, `complexidade_estimada`, `status`, `criado_por`, `data_criacao`). **Mudança de comportamento**: cada geração substitui o conjunto do KPI (`DELETE WHERE kpi_id = ?` + INSERTs na mesma transação — FR-016), garantindo exatamente um conjunto vigente por KPI (SC-009).

### 1.4 `indicador`, `tipo_requisito`, `categoria_nao_funcional` (sem alteração)

Catálogos/seed inalterados.

## 2. Máquina de estados — `kpi.status`

```text
                (agente ou endpoint manual, com claim)
     ┌──────────────────────────────────────────────────────┐
     │                                                      ▼
  ┌──────┐   Ollama OK: substitui requisitos,     ┌────────────┐
  │CRIADO│   limpa ultimo_erro/tentativas         │ PROCESSADO │
  └──────┘                                        └────────────┘
     │                                                 │
     │ Ollama erro / parse inválido                    │ regeneração manual
     ▼                                                 │ (claim + mesmas regras)
  ┌──────┐  retry: elegível após Cooldown(tentativas)  │
  │FALHA │◄────────────────────────────────────────────┘
  └──────┘  (tentativas++ na nova falha)
```

| De | Evento | Para | Efeitos na mesma transação |
|---|---|---|---|
| *(novo)* | `POST /api/v1/kpis` (insert de KPI+METAS) | `CRIADO` | default da coluna |
| `CRIADO` | geração bem-sucedida (agente ou manual) | `PROCESSADO` | `DELETE requisito_kpi(kpi_id)` + INSERTs; `ultimo_erro=NULL`, `tentativas_falha=0`, `data_ultima_tentativa=NOW()` |
| `CRIADO` | geração falhou | `FALHA` | `tentativas_falha++`, `ultimo_erro=<PT-BR>`, `data_ultima_tentativa=NOW()` |
| `FALHA` | nova tentativa elegível, sucesso | `PROCESSADO` | idem linha PROCESSADO (conjunto substituído) |
| `FALHA` | nova tentativa elegível, falha | `FALHA` | `tentativas_falha++`, `ultimo_erro=<novo>`, `data_ultima_tentativa=NOW()` (reinicia a janela vigente) |
| `FALHA` | nova tentativa **antes** do cooldown | `FALHA` (sem mudança) | recusa `ErrCooldownAtivo` → HTTP 409 (FR-013) |
| qualquer | geração iniciada enquanto claim ativo | *(sem mudança)* | recusa `ErrKPIEmProcessamento` → HTTP 409 (FR-017) |
| `PROCESSADO` | regeneração manual elegível (claim livre) | `PROCESSADO`/`FALHA` | substituição idempotente (FR-016) / transição de falha |

**Elegibilidade do agente** (regra pura `Elegivel`, R4):

- `CRIADO` → sempre elegível.
- `FALHA` → elegível quando `now ≥ data_ultima_tentativa + Cooldown(tentativas_falha)`,
  com `Cooldown(n) = 15 min se n ≤ 5; 24 h se n ≥ 6` (FR-006).
- `PROCESSADO` → nunca elegível **para o varredor do agente**; o endpoint manual aceita regeneração de `PROCESSADO` (FR-016) — a barreira de cooldown aplica-se somente a `FALHA`.

**Claim (não é estado):** trava em memória por instância (`service/claims.go`); adquirido antes de qualquer chamada ao Ollama e liberado ao concluir (inclusive no cancelamento de shutdown). Não há coluna de claim — coordenação entre instâncias está fora de escopo (Premissas, FR-012).

## 3. Modelos de domínio (`models/models.go`)

| Struct | Mudança |
|---|---|
| `KPI` | + `Status`, `TentativasFalha`, `UltimoErro`, `DataUltimaTentativa` (tags `db:`) |
| `KPIResponse` | + `Status string json:"status"` + `ErroProcessamento string json:"erro_processamento,omitempty"` — usada em GET por ID, GET lista e na criação |
| `CompleteKPIResponse` | inalterado (agrega `KPIResponse` — os campos novos fluem pelo `kpi`) |
| `CreateKPIRequest` / `MetaRequest` | inalterados (nenhum campo de status aceito no request) |
| `RequisitoKPI`, `Meta`, `MetaResponse` | inalterados |

## 4. Relacionamentos (resumo)

```text
indicador 1 ─── * kpi 1 ─── * meta
                  │
                  │ 1
                  ▼ *
            requisito_kpi * ─── 1 tipo_requisito
                  │
                  └─────── * ─── 1 categoria_nao_funcional (opcional)
```

## 5. Regras de consistência

1. **Atomicidade da transição**: substituição de requisitos + mudança de `kpi.status` (e colunas auxiliares) ocorrem na MESMA transação (FR-016, FR-005/FR-006) — nunca status novo com conjunto antigo de requisitos, nem vice-versa.
2. **Criação atômica**: KPI + METAS em transação única; falha → rollback total, mensagem PT-BR, sem ID (FR-003, SC-006).
3. **Claim precede a geração**: nenhuma chamada ao Ollama ocorre sem claim; claim liberado em todos os caminhos de saída (FR-017).
4. **Sequência do agente**: 1 registro por vez; nenhum paralelismo de chamadas Ollama (Constituição V).
5. **Retomada**: estado persistido em colunas — restart não perde `CRIADO`/`FALHA` nem o contador de tentativas (FR-011).
6. **Reset histórico**: `scripts/reset.sql` remove `requisito_kpi → meta → kpi` (ordem de FK), manual e idempotente; a aplicação nunca apaga dados (FR-014, SC-012).
