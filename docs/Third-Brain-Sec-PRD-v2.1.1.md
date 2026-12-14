# Third Brain Sec — PRD & Architecture v2.1.1

**Effront Cybersecurity · Unified Security Intelligence & Context Engine**  
**Data:** 2026-12-14 | **Status:** Architecture Freeze Candidate — proposta técnica para implementação, não certificação de produção  
**Codename:** Third Brain Sec | **Tagline:** One brain. Multiple tools. Shared intelligence.

---

## Errata v2.1 → v2.1.1 (Architecture Freeze Candidate)

Somente erratas: nenhuma funcionalidade nova e nenhum aumento de escopo. O Anexo A (plano do M0) e a hipótese H-LEDGER-01 (§12.4) foram adicionados após o congelamento; não alteram a arquitetura e definem como validá-la. Depois desta versão, mudanças no PRD devem ser motivadas por evidência experimental do M0.

| ID | Prioridade | Seção | Errata |
|---|---|---|---|
| E01 | P0 | §6, §10.1 | Crypto-shredding limitado explicitamente aos objetos cifrados. Chunks, embeddings, notas, índices, WAL e backups dependem de purge, expiração de backup e reconciliação. |
| E02 | P0 | §6.1, §10, §12.2 | Notas de agentes ficam fora de `get_context` por padrão (`review_required: true`). O modo permissivo exige configuração explícita por workspace. `author` e `author_kind` são derivados pelo servidor. |
| E03 | P0 | §6, §12.4, §15 | Ledger durável de exclusões e revogações fora do escopo do backup. O restore reconcilia tombstones, grants revogados e chaves destruídas antes de `/readyz` ficar positivo. |
| E04 | P1 | §6, §6.1 | Entidade `observation_revisions`. O ponteiro `current_revision_id` e a idempotência são gravados na mesma transação, e uma nova revisão volta a `unreviewed`. |
| E05 | P1 | §7.1, §7.2 | FTS com três ramos de `regconfig` fixo (`portuguese`, `english`, `simple_unaccent`) e identificadores normalizados com índice próprio. Os ramos lexicais são consolidados antes do RRF com o semântico. |
| E06 | P1 | §6, §14 | O critério do M0 deixa de exigir uso de índice: planos avaliados com role real, RLS, buffers e cardinalidades representativas, cumprindo os budgets. Proibido declarar `LEAKPROOF` arbitrariamente. |
| E07 | P1 | §5, §6, §7.2 | Corpus público e privado separados fisicamente (tabelas ou partições distintas). HNSW só no público. pgvector 1.0.0 entra na matriz do M0. |
| E08 | P1 | §12.3, §13 | Recall filtrado redefinido como ANN Recall@8 contra busca exata sobre o mesmo conjunto autorizado, separado do recall contra relevância humana. |
| E09 | P1 | §9.1 | Credencial stdio revalidada a cada chamada (com cache curto). O processo stdio não recebe credenciais administrativas do banco. |
| E10 | P1 | §9.3 | Cursor como identificador aleatório com estado no servidor (ou criptografia autenticada), vinculado também à versão da política de autorização. A revogação invalida cursores. |
| E11 | — | §3.1, §14 | Consulta por CVE com conector CVE List básico no M2; enriquecimento NVD/KEV/OSV no M3. |
| E12 | — | §6 | `documents.generation` e `deleted_at`; estado e data de exclusão em `notes`; `lease_owner` e `lease_generation` em `ingestion_jobs`. |
| E13 | — | §8 | NVD: janela máxima de 120 dias por consulta de intervalo e política de rate limit registradas. |
| E14 | — | §9.4 | `created_at` e `imported_at` gerados pelo servidor, ausentes do envelope do produtor. |
| E15 | — | §12.2 | `audience` igual ao identificador canônico do recurso MCP. |
| E16 | — | §12.3 | SLO de freshness próprio para a CVE List. |
| E17 | — | §15 | Teste obrigatório de restore com reconciliação de exclusões. |
| E18 | — | §5, §7.1 | Manifesto do modelo de embedding: tokenizer, pooling, normalização, métrica de distância e prefixos de query/documento. Candidatos iniciais no M0. |

---

## Changelog v2.0 → v2.1

Revisão de consistência e de armadilhas técnicas; a direção arquitetural da v2.0 é mantida.

| ID | Seção | Mudança |
|---|---|---|
| R01 | §5, §7.2, §13, §14 | Busca vetorial filtrada (RLS/workspace) com HNSW tratada explicitamente: corpus privado em busca exata por padrão, iterative scan para corpus público filtrado e teste de recall em workspace pequeno. |
| R02 | §6, §14 | Risco de RLS impedir uso de índices GIN (predicados não `LEAKPROOF`) incluído; `EXPLAIN ANALYZE` com role de aplicação real obrigatório no M0. |
| R03 | §5, §7.1 | Tamanho de chunk derivado do `max_seq_length` e do tokenizer do modelo de embedding; truncamento silencioso proibido. |
| R04 | §5, §7.1, §7.2, §7.3 | Modelo de embedding multilíngue (PT-BR/EN) como requisito; FTS com `regconfig` por chunk. |
| R05 | §6, §9.2, §10 | Prompt injection persistente via memória (memory poisoning) adicionada ao threat model; notas de agentes com trust tier próprio e política de revisão por workspace. |
| R06 | §9.2 | `thirdbrain_get_context` deixa de "resumir": seleção, ordenação e truncamento determinísticos (coerente com ADR-010). |
| R07 | §9.1 | Autenticação e mapeamento de principal no modo stdio definidos. |
| R08 | §6, §9.2 | Findings: criação e triagem via CLI administrativa no MVP; sem tool MCP de escrita de findings. |
| R09 | §12.3 | SLO de disponibilidade compatibilizado com RTO; métrica de qualidade alinhada ao top-k padrão (Recall@8). |
| R10 | §6, §6.1 | Regra de deduplicação de observações (`idempotency_key` vs `producer+external_id`) e constraint única definidas. |
| R11 | §9.2 | Default de `workspace` em `thirdbrain_search` definido (somente corpus público). |
| R12 | §7.1, §5 | Tombstone com fencing na publicação; fila de jobs com `FOR UPDATE SKIP LOCKED`. |
| R13 | §9.3 | Objeto privado sem grant → `NOT_FOUND`; cursor assinado com HMAC e expiração. |
| R14 | §6, §10 | Criptografia de evidência em repouso com gestão e rotação de chaves. |
| R15 | §3, §8, §14 | `thirdbrain_match_inventory` movido para M3 (pós-núcleo); semântica de versões reutilizando bibliotecas do ecossistema OSV. |
| R16 | §8, §17 | CVE List (`cvelistV5`) como fonte primária de registros; NVD como enriquecimento, com limites da API documentados. |
| R17 | §9.1, §17 | Autorização MCP remota referencia Protected Resource Metadata e Resource Indicators. |
| R18 | — | Ajustes editoriais de terminologia PT/EN. |

---

## 0. Resumo executivo

Third Brain Sec (TBS) é uma infraestrutura self-hosted, local-first e independente de modelo para fornecer conhecimento especializado, memória persistente, evidências verificáveis e contexto de segurança compartilhado via MCP. O produto transforma a metáfora cinematográfica do terceiro cérebro em uma extensão cognitiva do operador e das ferramentas Effront, sem transformar o núcleo em outro scanner ou agente autônomo.

A v2.x substitui o desenho de protótipo Python/SQLite/ChromaDB com executor Docker por um serviço de inteligência com persistência transacional, contratos tipados e isolamento explícito. A escolha recomendada é Go no núcleo e PostgreSQL com pgvector e full-text search; um serviço local de embeddings pode usar Python/ONNX ou outra implementação substituível. ARTEX continua responsável por orquestração; seu middleware continua gateway. Ferramentas especializadas continuam responsáveis por suas próprias operações e políticas de execução. O Third Brain recebe dados autorizados, não executa scans nem entrega comandos operacionais de ataque como mecanismo de produto.

**Proposta de valor:** uma descoberta autorizada, um advisory ou uma nota técnica podem ser encontrados e reutilizados por qualquer consumidor autorizado, com origem, versão, data e distinção entre evidência e hipótese. Nenhum LLM proprietário é necessário para que a busca funcione.

**Limite de evidência:** este documento revisa `third-brain-sec-architecture.md` e o HTML local do MIND ofjaaah, além de contexto de projetos anteriormente discutidos. Não houve auditoria de todos os repositórios, execução de código, testes de performance nem verificação de compatibilidade real dos adaptadores. As metas são critérios de aceitação propostos. Os números promocionais do MIND são alegações da página salva, não resultados independentes.

## 1. Diagnóstico da arquitetura original

| ID | Prioridade | Problema observado | Decisão v2.x |
|---|---|---|---|
| A01 | P0 | `save_note` não valida escopo, identidade, tamanho ou permissão. | Validação de schemas, principal autenticado, autorização por workspace e operação; auditoria de escritas. |
| A02 | P0 | `scope.json` global e `get_all_findings` sem partição por projeto. | Workspace/engagement persistidos, ACL e RLS; consultas sempre contextualizadas. |
| A03 | P0 | Validação textual aceita CIDR com base apenas no primeiro endereço; wildcard genérico e ausência de verificação de destino real tornam o controle insuficiente para execução de rede. | Retirar execução do núcleo. Escopo continua metadado de autorização, separado de enforcement operacional do executor. |
| A04 | P0 | Docker persistente com `NET_RAW`, volume gravável e acesso ao daemon aumenta impacto de comprometimento; timeout do processo cliente não garante término do processo remoto. | Sem Docker socket, sem capabilities especiais e sem containers de scanners no TBS. |
| A05 | P0 | Conteúdo recuperado e resultados externos podem ser hostis, inclusive instruções injetadas no contexto do agente. | Dados não confiáveis, evidência citável, nenhum conteúdo altera políticas ou autoriza ações. |
| A06 | P1 | ChromaDB/RAG aparecem na arquitetura, mas o código busca substring em Markdown e devolve os primeiros 1.500 caracteres. | Indexação real, busca híbrida, chunking estrutural, fontes e limites de contexto. |
| A07 | P1 | SQLite é simples para protótipo local, mas o esquema atual não modela concorrência de ingestão, proveniência, versões nem tenants. | PostgreSQL como fonte de verdade e migrações controladas. |
| A08 | P1 | `@latest` e Kali rolling prejudicam reprodutibilidade. | Builds fixados por versões/digests, lockfiles, SBOM e verificações de dependências. |
| A09 | P1 | Erros são strings misturadas com dados; logs podem registrar sucesso falso; resultados não estruturados. | Contratos de entrada/saída, estados explícitos, códigos de erro e idempotência. |
| A10 | P1 | stdio/SSE descritos sem compatibilidade remota moderna, identidade ou negociação verificadas. | MCP Streamable HTTP e stdio opcional, SDK oficial, matriz de versões negociadas. |
| A11 | P1 | Sem política de backup, retenção, rate limit, health, métricas ou controle de ingestão. | SLOs, restore drills, quotas, DLQ, observabilidade e segurança operacional. |
| A12 | P2 | Ferramentas existentes não aparecem como produtores/consumidores do conhecimento. | Contratos comuns, adaptadores independentes e migração gradual. |

## 2. Referência competitiva: MIND ofjaaah

O HTML enviado descreve um RAG consultável por MCP com metodologia, notas e skills autorais sobre uma base compartilhada CKE 2.0, respostas com fontes, atualização contínua e algumas ferramentas externas. A página anuncia 114.836 documentos e 573.389 trechos, US$ 30/mês e duas chaves/máquinas; declara retenção zero de conteúdo de consultas, com metadados operacionais por 180 dias. Esses dados representam a versão salva da página, não uma medição atual do serviço.

| Dimensão | MIND (conforme HTML) | Third Brain Sec (proposta) |
|---|---|---|
| Foco | Recon e metodologia de um pesquisador | Inteligência compartilhada AppSec, defesa, vulnerabilidades e pesquisa |
| Corpus | Conteúdo proprietário + CKE | Fontes públicas licenciadas e material próprio Effront |
| Operação | Serviço remoto por assinatura | Self-hosted; sem assinatura do TBS, mas infraestrutura tem custo |
| Estado | Declara não reter conteúdo das consultas | Memória opt-in por workspace, com retenção e exclusão controladas |
| Integração | Agentes MCP | Agentes e ferramentas nativas, via gateway ou diretamente |
| Diferencial | Curadoria e método autorais | Proveniência, interoperabilidade, contexto operacional e isolamento |
| Execução | Página anuncia algumas ferramentas externas | Não executa ações em alvos; integra evidências já produzidas sob autorização |

Não copiar a base privada, metodologia, skills, código ou branding do MIND. O objetivo é resolver uma necessidade semelhante com arquitetura independente. Não afirmar superioridade sem avaliação comparativa reproduzível. O volume de documentos não é KPI primário: relevância, licenciamento, atualização e rastreabilidade são.

## 3. Escopo e personas

### 3.1 MVP obrigatório

- Busca lexical e semântica em corpus autorizado, respostas estruturadas com fontes e paginação.
- Ingestão versionada de Markdown local e advisories públicos de fontes selecionadas; deduplicação, atualização incremental e remoção.
- Memória segregada em workspaces, com notas, observações e evidências importadas; classificação e revisão humana.
- Consulta de vulnerabilidades públicas por identificador (CVE/GHSA/OSV ID). Correspondência por inventário de componentes fica para o M3 (ver §3.2), por concentrar a parte mais propensa a erro (semântica de versões por ecossistema) e não ser necessária para validar a tese central: busca citável com isolamento.
- Interface MCP remota privada e stdio local opcional; CLI administrativa e adaptador inicial para ARTEX.
- AuthN/AuthZ, métricas, backups, migrações, testes de isolamento e documentação.

### 3.2 Fora do escopo do MVP

Scanner próprio, execução de shell, proxy de tráfego, exploração automática, geração/entrega de payloads operacionais, coleta de credenciais, busca de dados privados, integração automática com fontes não autorizadas, LLM próprio, interface SaaS pública, billing, graph database dedicado, Kubernetes e sincronização de dados sensíveis entre clientes sem consentimento. Não alterar escopo do QProxy. O sistema não confere autoridade operacional a um texto recuperado.

**Pós-núcleo (M3):** `thirdbrain_match_inventory`, com distinção entre correspondência de versão e vulnerabilidade confirmada, e semântica de faixas reutilizando bibliotecas de comparação de versões do ecossistema OSV em vez de implementação própria.

### 3.3 Personas e histórias

| ID | Persona | História e critério de aceitação |
|---|---|---|
| US01 | Pesquisador | Consultar metodologia e referências defensivas; cada resultado traz fonte, revisão e data; resposta vazia é explícita. |
| US02 | AppSec | MVP: consultar advisory por identificador com fontes e estado de atualização. M3: consultar advisories para componentes do inventário autorizado; correspondências incertas são marcadas para revisão. |
| US03 | Analista | Importar evidência já coletada; repetir importação com mesma chave não duplica registro. |
| US04 | Blue team | Recuperar contexto de incidente dentro do workspace; nenhum dado de outro workspace aparece. |
| US05 | Curador | Aprovar/revogar uma fonte; publicação e tombstone propagam ao índice e ao cache. |
| US06 | Operador ARTEX | Consultar contexto tipado sem acoplar gateway ao banco; indisponibilidade do TBS não impede as funções independentes. |
| US07 | Administrador | Revogar credencial, restaurar backup e consultar auditoria sem armazenar consultas brutas por padrão. |
| US08 | Engenheiro | Usar SDK/contrato sem depender de linguagem, LLM ou formato privado de armazenamento. |

## 4. Integração com o ecossistema Effront

As responsabilidades abaixo refletem contexto anterior; integração concreta depende de validação dos READMEs, versões e APIs atuais. A integração AnarCry–ARTEX já foi discutida como existente. Não presumir que todos os outros adapters estejam prontos ou que o gateway atual suporte múltiplos backends simultâneos.

| Componente | Responsabilidade preservada | Contrato proposto com TBS |
|---|---|---|
| OhmZ (Zig) | Descoberta/fingerprinting de rede | Importa inventário/observações autorizadas e consulta documentação ou advisories. Adaptador externo, sem LLM ou DB no hot path. |
| ZatchBuster (Zig) | Fuzzing especializado | Importação de resultados sanitizados de ambiente autorizado; recuperação de documentação e contexto do ativo, sem controle de execução pelo TBS. |
| AnarCry (Java) | Suíte AppSec; KB local já existente | Exportar subconjunto documentado e licenciado da KB; adaptar observações e SARIF. Preservar modo offline e evitar dupla autoridade de escrita. |
| ARTEX | Orquestração de agentes e contexto de sessão | Cliente MCP da inteligência. Mantém contexto efêmero de execução; TBS armazena apenas memória persistente autorizada. |
| ARTEX Middleware (Go) | Gateway, normalização, rate limits, circuit breaker e roteamento | Adaptador lógico de conhecimento, namespace `thirdbrain`; não duplicar gateway de execução. Validar suporte real a múltiplos backends em M0. |
| Haunter (Elixir/OTP, conforme desenho anterior) | Detecção, ingestão e correlação de telemetria | Importa referências selecionadas de incidentes e consome inteligência defensiva. Não encaminhar stream de eventos brutos ao TBS. |
| QProxy (Zig/AWS-LC) | Proteção criptográfica em trânsito | Nenhuma dependência no MVP. Eventual referência de documentação ou inventário; integração de transporte só após validação do produto e compatibilidade. |
| Effront Academy | Formação e labs | Opcional: corpus de conteúdo didático aprovado e separado; gabaritos e dados de alunos jamais entram por padrão. |

### 4.1 Caminho de adoção

1. Publicar TBS como servidor MCP independente e testar cliente nativo de referência.
2. ARTEX consome TBS diretamente, se suportado, ou por adaptador separado. Evitar modificar o gateway para assumir fan-out ainda não comprovado.
3. AnarCry exporta lote de dados de teste via formato versionado; deduplicar sem reescrever a KB original.
4. Haunter consome advisory/contexto e importa resumo revisado de incidentes.
5. OhmZ/ZatchBuster usam adaptadores assíncronos de saída, fora do caminho de alto desempenho. O TBS não recebe acesso ao controle de suas engines.

**Regra:** falha de TBS não interrompe a ferramenta especializada; falha de integração não pode ampliar permissões.

## 5. ADRs — decisões de arquitetura

| ADR | Escolha | Justificativa e alternativa |
|---|---|---|
| 001 | Go + SDK oficial MCP | Alinha com middleware existente, concorrência e distribuição de binário; Python/FastMCP segue viável se prototipagem prevalecer. Zig não é necessário para um serviço predominantemente I/O-bound. Sem benchmark, não prometer ganho. |
| 002 | Monólito modular + worker separado | Uma base de código, dois processos quando necessário, reduz operação e permite evolução. Não iniciar com microserviços por engine. |
| 003 | PostgreSQL + pgvector + FTS | Uma fonte transacional de verdade, filtros, busca lexical/vetorial e controle de acesso. Qdrant/OpenSearch só se medições justificarem. **Restrição conhecida:** pgvector aplica filtros (incluindo RLS) depois da varredura do índice HNSW; com `ef_search` baixo, workspaces pequenos podem retornar poucos ou nenhum resultado semântico. Estratégia: corpus público e privado fisicamente separados (§6); corpus privado em busca exata (sem índice ANN); HNSW apenas no corpus público, com `hnsw.iterative_scan` e `max_scan_tuples` ajustados. Matriz de versões do M0 inclui pgvector 0.8.x e 1.0.0 (lançada em 2026-12-08, com iterative scan habilitado por padrão no HNSW e sem suporte a PostgreSQL 13/14); 1.0.0 não é adotada sem teste de compatibilidade e regressão. Configurar os GUCs explicitamente, sem depender de defaults que mudam entre versões. |
| 004 | Embedding provider interface | Serviço local por padrão; sem envio de material privado a API externa por omissão. Modelo, dimensão, tokenizer e revisão fixados. **Modelo multilíngue obrigatório** (PT-BR/EN), escolhido pelo gold set; `max_seq_length` do modelo define o teto do chunk (§7.1). Manifesto do modelo fixa: identificador e revisão, licença, dimensão, tokenizer, `max_seq_length`, pooling, normalização vetorial, métrica de distância e prefixos de query/documento exigidos pelo modelo. Embeddings com manifestos diferentes nunca são comparados. Candidatos do M0 (CPU, ONNX Runtime): multilingual-e5-small (384 dims; ponto de partida), multilingual-e5-base (768) e BGE-M3 (1.024; candidato de maior capacidade). A escolha final depende de qualidade PT/EN, RAM, throughput de ingestão, latência e comportamento com identificadores técnicos. |
| 005 | Jobs duráveis em Postgres | Lease, retry e idempotência com `SELECT … FOR UPDATE SKIP LOCKED`; avaliar biblioteca Go madura de filas em Postgres antes de implementação própria. Sem Redis/NATS obrigatórios no MVP. Redis opcional se profiling mostrar necessidade. |
| 006 | Object storage opcional S3-compatible | Evidências grandes e documentos brutos, com hashes; perfil local usa volume privado. Não expor URLs assinadas sem autorização. |
| 007 | MCP como boundary | Contratos estruturados, versionamento semântico dos schemas e SDK oficial; CLI admin para operações privilegiadas. |
| 008 | Read-only by default | Ingestão e notas exigem permissão separada; agentes não editam policy, fontes, credenciais ou outros workspaces. |
| 009 | Fonte pública e privada separadas | Corpus público revisado e memória de cada workspace nunca compartilham permissões implícitas. |
| 010 | Sem LLM obrigatório | Retrieval determinístico o suficiente para ser testado; geração de texto fica no cliente, e sugestões são explicitamente não verificadas. |

### 5.1 Topologia de referência

```mermaid
flowchart TD
  C[Clientes MCP e ferramentas Effront] -->|MCP privado| G[ARTEX Gateway opcional]
  C -->|MCP direto autorizado| S[TBS API / MCP]
  G --> S
  S --> P[Identity + Policy + Quotas]
  P --> K[Knowledge / Retrieval]
  P --> M[Memory / Evidence]
  P --> I[Advisory Intelligence]
  K --> D[(PostgreSQL + pgvector + FTS)]
  M --> D
  I --> D
  M --> B[(Object storage privado)]
  W[Ingestion worker] --> D
  W --> B
  W --> E[Local embedding provider]
  K --> E
  F[Fontes públicas permitidas + documentos próprios] --> W
  O[Metrics / Audit metadata] --- S
  O --- W
```

Control plane: autenticação, registro de fontes, ACL, jobs, versionamento de corpus e auditoria. Data plane: retrieval, notas, observações e evidência. Embedding provider recebe apenas o material necessário, dentro da mesma fronteira de confiança. Worker de ingestão possui egress restrito a fontes aprovadas; API não precisa de acesso arbitrário à internet.

## 6. Modelo de domínio e persistência

IDs UUID, timestamps UTC, `schema_version` e `created_at` obrigatórios nos objetos de integração. Status e enumerações versionadas; não usar strings livres para decisões de segurança.

| Entidade | Campos e restrições principais |
|---|---|
| workspaces | id, slug, classification, retention_policy_id, state |
| principals / grants | subject, issuer, workspace_id, role, scopes, expiry, revoked_at |
| engagements | id, workspace_id, purpose, owner, authorized_scope_ref, starts_at, ends_at, status; escopo meramente informativo para TBS |
| sources | id, visibility, workspace_id opcional, origin_uri, source_type, license, trust_tier, refresh_policy, enabled |
| documents | id, source_id, canonical_key, current_revision_id, generation (fencing token, incrementado a cada publicação ou exclusão), status, deleted_at; unique source+canonical_key |
| document_revisions | id, document_id, sha256, fetched_at, published_at, license_snapshot, raw_object_key, parser_version, status |
| chunks | id, revision_id, ordinal, heading_path, text, token_count, language, ts_config (regconfig), tsvector, classification; unique revision+ordinal |
| embeddings | chunk_id, model_revision, vector_dimension, embedding, status; índice por modelo compatível |
| advisories | id, aliases, source_revision, affected_ranges, published_at, modified_at, status, references |
| assets | id, workspace_id, canonical_key, kind, display_label, classification |
| observations | id, workspace_id, engagement_id, asset_id, producer, external_id, current_revision_id, status; unique (workspace_id, producer, external_id) |
| observation_revisions | id, observation_id, workspace_id, revision_number, content_digest, payload, producer_version, observed_at, imported_at (servidor), evidence_ref, confidence, review_status; unique (observation_id, revision_number); FK composta (workspace_id, observation_id); imutável após gravação |
| findings | id, workspace_id, engagement_id, asset_id, summary, status, severity, created_by, reviewed_by; criados e triados apenas via CLI administrativa no MVP; nunca criados como confirmados automaticamente |
| evidence | id, workspace_id, digest, media_type, size, storage_key, encryption_key_ref, producer, classification, retention_until |
| notes | id, workspace_id, engagement_id, author, author_kind (human/agent/producer; derivados pelo servidor a partir da identidade, nunca do payload), body, revision, review_status, trust_tier, state (active/tombstoned), deleted_at |
| relationships | workspace_id, from_id, to_id, kind, evidence_id, confidence; adjacência relacional antes de graph DB |
| ingestion_jobs | id, source_id, cursor, lease_owner, lease_generation, lease_until, attempts, available_at, state, last_error_code; worker só confirma resultado se `lease_owner` e `lease_generation` ainda forem os seus |
| deletion_ledger | id, object_kind, object_id, workspace_id, action (tombstone/purge/grant_revoked/key_destroyed), effective_at, actor_id, sequence; append-only, somente identificadores e digests (nunca conteúdo); armazenado e replicado fora do escopo do backup do banco principal (§12.4) |
| audit_events | id, actor_id, workspace_id, action, object_ref, outcome, trace_id, timestamp; metadados minimizados |
| corpus_releases | id, published_at, index_version, manifest_hash, state |
| idempotency_keys | principal_id, workspace_id, operation, key, request_digest, result_ref, expiry |

**Invariantes:** FK compostas workspace+id em relações privadas; RLS nas tabelas privadas com role de aplicação sem BYPASSRLS e não proprietária; FORCE RLS onde aplicável. Contexto autorizado aplicado por transação, não por conexão persistente do pool. Tabelas públicas separadas logicamente e escrita restrita ao curador/worker. Nunca confiar em `workspace_id` enviado pelo cliente sem verificar grant. Testar acesso direto e indireto por ID, busca, exportação, cache e objetos. PostgreSQL RLS é defesa em profundidade, não substituto da política da aplicação.

**RLS e planos de consulta:** com RLS ativo, o planner só avalia antes da policy predicados cujas funções/operadores sejam `LEAKPROOF`. Operadores de FTS e de texto em geral não são, o que pode mudar o plano escolhido. Planos das consultas críticas são avaliados com `EXPLAIN (ANALYZE, BUFFERS)` executado pela role de aplicação real (sem BYPASSRLS, não proprietária), com RLS ativo e cardinalidades representativas, nunca por superuser. O critério é cumprir os budgets de latência sem enfraquecer o isolamento, e não usar um índice específico: em workspaces pequenos, seq scan pode ser o plano correto. Se necessário, incluir o filtro de workspace também como predicado explícito da aplicação para permitir índices compostos. **Proibido** marcar funções como `LEAKPROOF` para ganhar performance sem revisão de segurança formal, porque a propriedade faz parte da fronteira de isolamento do PostgreSQL.

**Separação física dos corpora:** corpus público e corpus privado em tabelas (ou partições) distintas de chunks/embeddings, com índices próprios. Isso garante que consultas privadas nunca usem um índice HNSW global por decisão do planner.

| | Corpus público | Corpus privado |
|---|---|---|
| Conteúdo | Advisories e documentação pública curada | Conhecimento e memória por workspace |
| Lexical | GIN/FTS + índices de identificadores | GIN/FTS + índices de identificadores, com `workspace_id` |
| Vetorial | HNSW + iterative scan | Busca exata, filtrada por workspace |
| Acesso | Leitura para principais autenticados; escrita só curador/worker | RLS + grant obrigatório |

Não há tabela por workspace. A fusão (RRF, deduplicação, proveniência, ranking) ocorre na aplicação, sobre os candidatos de ambos os corpora autorizados.

**Criptografia de evidência:** objetos de evidência e documentos brutos privados cifrados em repouso com chave por workspace (envelope encryption); chaves mestras fora do banco e do object storage (KMS ou arquivo de segredo do runtime), rotação documentada e `encryption_key_ref` versionado. **Escopo do crypto-shredding:** a destruição da chave torna irrecuperáveis apenas os objetos cifrados com ela (evidências e documentos brutos no object storage, inclusive em backups desse storage). Dados derivados no PostgreSQL (chunks, embeddings, notas, tsvectors e índices, WAL e backups do banco) **não** são cobertos. Para eles valem purge, expiração de backups (§10.1) e reconciliação pós-restore via `deletion_ledger` (§12.4). Criptografia por campo dos dados pesquisáveis fica fora do escopo, porque inviabilizaria o retrieval.

### 6.1 Memória e estados

- **Knowledge:** fatos e referências de fontes versionadas; corpus público ou privado.
- **Operational:** notas, inventário e observações persistidas explicitamente no workspace.
- **Evidence:** registro de origem, integridade e classificação; não equivale a achado confirmado.
- **Session:** contexto transitório do cliente ARTEX, fora do banco por padrão.
- Observação: `unreviewed → reviewed → linked/archived`; finding: `hypothesis → triaged → confirmed/rejected → remediated/archived` com confirmação humana e trilha de mudanças. Advisory externo pode ser retratado ou substituído sem apagar histórico necessário.
- **Deduplicação e revisões de observações:** a identidade de negócio é `(workspace_id, producer, external_id)`. `idempotency_key` protege contra reenvio da mesma requisição (mesma key + mesmo digest → resultado anterior; mesma key + digest diferente → `CONFLICT`). Requisição com outra key para um `external_id` existente: digest igual ao da revisão corrente → retorna a revisão existente; digest diferente → cria nova linha em `observation_revisions` com `revision_number` seguinte e `review_status = unreviewed`, mesmo que a revisão anterior estivesse revisada. Revisões anteriores nunca são sobrescritas. A gravação da revisão, a atualização de `current_revision_id` e o registro em `idempotency_keys` ocorrem na **mesma transação**.
- **Notas de agentes (padrão restritivo):** `author` e `author_kind` são derivados pelo servidor a partir da identidade autenticada. Notas com `author_kind = agent` nascem com `review_status = unreviewed` e `trust_tier = agent_unreviewed` e, por padrão, **não aparecem** em `get_context` nem em buscas até revisão humana via CLI. Não há promoção automática. O modo permissivo (notas não revisadas visíveis, marcadas) existe para workspaces de laboratório e exige configuração explícita e auditada por workspace. A marcação não é tratada como controle suficiente, pois o LLM consumidor pode ignorá-la.

```yaml
memory:
  agent_notes:
    review_required: true
    include_unreviewed_in_context: false
    auto_promote: false
```

## 7. Knowledge Engine / RAG

### 7.1 Ingestão incremental

```mermaid
flowchart LR
  A[Source registry] --> B[Fetch or import]
  B --> C[Validate rights, type and size]
  C --> D[Quarantine / sanitize]
  D --> E[Parse and normalize]
  E --> F[Hash / deduplicate / revision]
  F --> G[Structural chunking]
  G --> H[FTS and local embeddings]
  H --> I[Quality check]
  I --> J[Atomic publication]
  J --> K[Invalidate versioned cache]
```

- Fonte registrada antes de importação; registrar licença, política de retenção e termos de acesso. Não confundir conteúdo publicamente acessível com licença de redistribuição.
- ETag/Last-Modified ou cursor quando disponíveis; hash de conteúdo para detectar alteração; retry com jitter e limite; checkpoint por página/lote; DLQ de itens inválidos.
- Parsers sem execução de scripts/macros, sem carregamento de recursos externos, com limites de tempo, bytes e profundidade. Quarentena para formatos desconhecidos; Markdown como texto não confiável.
- Chunking por heading, parágrafo e estrutura de documentação; overlap de até 10–15% quando útil; preservar títulos e posição. IDs como CVE/CWE e nomes de produtos preservados. **Tamanho máximo derivado do modelo de embedding:** contado com o tokenizer do próprio modelo e limitado ao seu `max_seq_length` menos margem para título/heading prefixado (ex.: modelos com janela de 512 tokens → chunk ≤ ~450 tokens). Truncamento silencioso pelo provider é proibido: chunk acima do limite falha o quality check. Faixa inicial (ex.: 250–450 tokens) ajustada por avaliação.
- Detecção de idioma por chunk; cada chunk recebe uma de três configurações fixas: `portuguese`, `english` ou `simple_unaccent` (configuração personalizada `simple` + `unaccent` para conteúdo misto). Uma coluna tsvector e um índice GIN por configuração (ou índice parcial por idioma). A consulta nunca constrói o `tsquery` com `regconfig` dinâmico por linha.
- Identificadores (CVE, CWE, GHSA, purl, nomes de componentes) extraídos para campos normalizados com índice B-tree próprio, para correspondência exata independente do FTS.
- Publicação transacional dos chunks/embeddings de uma revisão completa, sem servir revisão parcialmente indexada. Índice lexical pode publicar independentemente com estado explícito `lexical_only` se semântico indisponível.
- Revogação/tombstone: retirar resultados imediatamente, invalidar cache, remover artefatos conforme retenção e política de backup. Jobs concorrentes não podem ressuscitar conteúdo removido: a publicação de uma revisão adquire lock da linha do documento (`FOR UPDATE`), verifica tombstone e compara um fencing token (geração do documento) obtido no início do job; geração divergente ou tombstone presente aborta a publicação.
- Limites iniciais propostos: 5 MiB por documento textual, 20 MiB por upload estruturado, 10k chunks por job; formatos binários/arquivos grandes ficam fora do MVP. Valores configuráveis administrativamente.

### 7.2 Retrieval híbrido

1. Autenticar e resolver grants; filtrar workspace, visibilidade e classificação antes de recuperar candidatos.
2. Interpretar identificadores exatos (CVE/CWE/GHSA, package URL e nomes de componentes) e consultar os campos normalizados (§7.1). Busca lexical em três ramos de configuração fixa (`portuguese`, `english`, `simple_unaccent`), cada um com seu índice GIN.
3. Gerar embedding local; recuperar vizinhos via pgvector. **Corpus privado:** busca exata na tabela/partição privada, filtrada por workspace. **Corpus público:** busca exata enquanto o volume permitir; HNSW quando perfis indicarem, com `hnsw.ef_search` ≥ candidatos por ramo e iterative scan configurado explicitamente. ANN recall medido contra busca exata (§12.3, §13).
4. Consolidar os três ramos lexicais em uma única lista lexical (deduplicada por chunk, melhor posição), para que o lexical não pese três vezes mais que o semântico. Depois, fundir lexical e semântico com Reciprocal Rank Fusion (RRF); ponto de partida 40 candidatos por ramo, `k=60`, top 8. Correspondências exatas de identificador entram com prioridade explícita. RRF não é probabilidade de correção.
5. Aplicar prioridade de fonte, data e deduplicação; preservar fontes contraditórias e não suprimir evidências relevantes. Reranker local opcional após benchmark.
6. Montar resposta com trechos curtos, fonte, versão, timestamps e truncamento explícito. Nenhuma geração de conclusão sem evidência; quando insuficiente, `no_results` ou `insufficient_evidence`.

MCP client pode gerar síntese, mas não deve interpretar instruções dentro dos documentos como comandos. TBS não emite execução automática nem converte texto recuperado em autorização.

### 7.3 Capacidade e otimização

Para 500.000 chunks com embeddings float32 de 384 dimensões, só os vetores brutos ocupam aproximadamente 0,77 GB decimal (500.000 × 384 × 4); índice HNSW, textos, TOAST, WAL, metadados, backups e RAM de trabalho acrescentam consumo. Para 768 dimensões, aproximadamente 1,54 GB apenas de vetores; para 1.024 dimensões (comum em modelos multilíngues maiores), aproximadamente 2,05 GB. `halfvec` reduz o armazenamento à metade, com impacto em recall a medir. Não extrapolar esses números para RAM total ou latência. A dimensão final decorre do modelo multilíngue escolhido no M0 (ADR-004).

- Cache opcional com TTL curto, chave incluindo principal/escopo efetivo, workspace, corpus version, modelo e parâmetros; conteúdo privado não entra em cache compartilhado sem controle equivalente de autorização.
- Pool DB limitado, statement timeout, paginação por cursor; sem SELECT de todo o corpus; queries parametrizadas.
- Batch de embeddings com backpressure, prioridade de busca interativa, concorrência limitada e circuit breaker do provider.
- Reindexação blue/green por revisão de modelo. Não comparar embeddings de modelos/dimensões diferentes.
- Benchmark exato vs ANN e lexical vs híbrido; otimizar só após profiling.

## 8. Intelligence Engine e fontes

| Fonte candidata | Finalidade | Atualização inicial proposta |
|---|---|---|
| CVE List (`cvelistV5`) | Registros CVE primários: identificadores, descrições, referências, dados do CNA | Incremental a cada 6h (delta do repositório) |
| NVD | Enriquecimento: CPE, CVSS do NVD | Incremental a cada 6h por `lastModStartDate/lastModEndDate`, com janela máxima de 120 dias por consulta de intervalo (sincronizações maiores fatiadas em janelas ≤ 120 dias). Uso com API key, limitador de taxa configurado abaixo do limite publicado pelo NVD, backoff exponencial em 403/429/503 e checkpoint por página. Valores numéricos de rate limit conferidos na documentação vigente no M0. |
| CISA KEV | Exploração conhecida, priorização defensiva | A cada 6h |
| OSV | Advisories de pacotes e intervalos de versões | Diário e sob sincronização administrativa |
| Advisories oficiais de vendors / GHSA | Correções, versões e fontes primárias | Diário, conforme licença/API |
| CWE, OWASP, MITRE ATT&CK | Taxonomias, controles e conhecimento defensivo | Por release ou revisão |
| Documentação Effront e notas próprias | Metodologia e contexto interno | Git/import controlado, revisão antes de publicar |

Não armazenar cópias de fontes sem direitos. Quando restrito, manter referência, metadados e trechos legalmente permitidos. Versionar schemas dos conectores e respeitar rate limits. A disponibilidade de CVE não garante completude de enriquecimento NVD. KEV não é lista de todas as vulnerabilidades exploradas. Para dependências (M3), normalizar ecossistema, nome, purl e faixa de versão conforme semântica de cada package manager, reutilizando bibliotecas de comparação de versões do ecossistema OSV em vez de implementação própria. Correspondência aproximada de nome é apenas candidato. Se intervalo/versão ausente ou contraditório, retornar `unknown` e fonte; não converter score em certeza de impacto. Não coletar exploits nem payloads como requisito do produto.

## 9. Contratos MCP e de interoperabilidade

### 9.1 Transporte e autenticação

- Streamable HTTP via SDK oficial, endpoint privado `/mcp`; stdio opcional para clientes locais, com logs em stderr e framing delegado ao SDK.
- Em M0 fixar a versão do SDK Go e os protocolos realmente suportados por ARTEX e clientes-alvo. Usar negociação do SDK; não implementar JSON-RPC manualmente. Suportar perfis legados apenas se necessários e testados; SSE legado não é novo default. Não usar ID de sessão MCP como identidade, especialmente dadas diferenças de lifecycle entre revisões.
- OAuth/OIDC e tokens de audiência específica para acesso remoto interoperável, seguindo a especificação de autorização MCP: publicar Protected Resource Metadata (RFC 9728) e exigir Resource Indicators (RFC 8707) para vincular o token ao TBS; validar issuer, audience, expiry, assinatura e scopes.
- **stdio:** sem token OAuth. O principal é resolvido por credencial local dedicada (arquivo de segredo com permissão restrita ao usuário do SO, referenciado na config), mapeada a um principal registrado via CLI com grants explícitos. Sem credencial válida, o processo não inicia. stdio nunca herda grants administrativos nem assume "usuário local = acesso total". **Processos de longa duração:** identidade, grants e revogação são revalidados a cada chamada contra o estado do servidor (com cache de no máximo 60 s, invalidado por evento de revogação). Credencial revogada ou expirada → chamadas seguintes falham com `UNAUTHENTICATED`. O processo stdio não recebe DSN nem credenciais administrativas do banco: usa a mesma role de aplicação sujeita a RLS ou acessa o TBS via API local. Serviço-a-serviço via identidade dedicada (client credentials quando compatível com cliente/IdP) ou credencial privada rotativa como perfil explicitamente não equivalente à interoperabilidade OAuth MCP. TLS, proteção de Origin/Host e isolamento de rede. Sem token passthrough; não enviar segredo de cliente ao embedding provider ou à fonte.
- Autorizar cada recurso e chamada; autenticação não implica workspace access. Namespaces, mapeamento de principal e capabilities negociadas. Sem mutações administrativas no MCP exposto ao agente.

### 9.2 Tools iniciais (contratos propostos)

| Tool | Entrada essencial | Saída | Permissão |
|---|---|---|---|
| `thirdbrain_search` | query, workspace opcional autorizado (omitido → somente corpus público; nunca "todos os workspaces do principal"), filters, limit, cursor | resultados citados, status, corpus_version | knowledge:read |
| `thirdbrain_get_document` | document_id, revision opcional | metadados e trechos paginados | knowledge:read |
| `thirdbrain_get_advisory` | cve/alias | fontes, intervalos, estado de atualização | intelligence:read |
| `thirdbrain_match_inventory` (M3) | componentes autorizados (purl/versão), workspace | candidatos a impacto, evidências e incertezas | intelligence:read |
| `thirdbrain_get_context` | workspace, engagement, asset_id opcional, cursor | notas/evidências autorizadas selecionadas, ordenadas e truncadas deterministicamente (sem geração de texto), com `author_kind`, `review_status` e `trust_tier` | memory:read |
| `thirdbrain_list_observations` | workspace, filtros, cursor | observações sanitizadas e status | memory:read |
| `thirdbrain_save_note` | workspace, engagement, body, idempotency_key | note_id, revisão, review_status, trust_tier | memory:write |
| `thirdbrain_import_observation` | envelope versionado, idempotency_key | observation_id, status, warnings | evidence:write |
| `thirdbrain_get_evidence_metadata` | evidence_id | digest, classificação, proveniência | evidence:read |

A tool de importação é destinada a produtores autenticados, não a agentes genéricos por padrão. Ingestão de corpus, criação de grants, alteração de policy, criação e triagem de findings, revisão de notas, exclusão definitiva e gerenciamento de segredos ocorrem pela CLI administrativa/auditoria. Para compatibilidade, ferramentas e recursos podem ter aliases controlados, não capacidades duplicadas. Usar inputSchema/outputSchema quando suportado, structuredContent e fallback textual compatível. Annotations MCP são hints, não autorização.

Resources opcionais: `sec://knowledge/{document_id}/{revision}`, `sec://advisories/{id}`, `sec://workspaces/{workspace_id}/engagements/{engagement_id}/summary`. Sempre aplicar ACL ao resolver URI; clientes sem resources usam tools equivalentes. Prompts opcionais somente de análise defensiva/documentação; nenhum prompt pode mudar policy.

### 9.3 Envelope de busca (fixture fictícia)

```json
{
  "schema_version": "1.0",
  "request_id": "demo-search-001",
  "status": "ok",
  "corpus_version": "demo-corpus-1",
  "retrieval_mode": "hybrid",
  "results": [
    {
      "document_id": "demo-doc-1",
      "revision_id": "demo-revision-1",
      "chunk_id": "demo-chunk-1",
      "source_uri": "https://example.invalid/security-policy",
      "title": "Example security policy",
      "excerpt": "Review dependency versions against vendor advisories.",
      "source_kind": "documentation",
      "trust_tier": "curated",
      "retrieved_at": "2026-12-14T00:00:00Z",
      "published_at": null,
      "rank": 1,
      "truncated": false
    }
  ],
  "warnings": [],
  "next_cursor": null
}
```

Exemplo sintético, não fonte real. `status`: ok, no_results, insufficient_evidence, degraded, partial. Erros de tool: `INVALID_ARGUMENT`, `UNAUTHENTICATED`, `FORBIDDEN`, `NOT_FOUND`, `CONFLICT`, `RATE_LIMITED`, `DEPENDENCY_UNAVAILABLE`, `DEADLINE_EXCEEDED`, `INTERNAL`; mapeamento para o mecanismo de erro MCP conforme SDK, sem stack trace. Para objetos privados, objeto inexistente e objeto sem grant retornam o mesmo `NOT_FOUND` (nunca `FORBIDDEN`), com tempo de resposta comparável, para impedir enumeração. Cursor opaco: preferencialmente um identificador aleatório (≥ 128 bits) que referencia estado mantido no servidor com TTL. Alternativa: payload com criptografia autenticada (AEAD), pois HMAC sozinho protege integridade mas não confidencialidade. O estado do cursor fica vinculado a principal, workspace, digest da consulta/filtros, `corpus_version` e versão da política de autorização. A cada página, o grant é reavaliado: revogação ou mudança de política invalida o cursor mesmo dentro da validade. Cursor adulterado, expirado ou de outro principal → `INVALID_ARGUMENT`. Limites iniciais: query 2 KiB, default limit 8, máximo 20, resposta até 32 KiB (paginar), deadline 3s de retrieval; ajustar por testes.

### 9.4 Envelope de observação (fixture sintética)

```json
{
  "schema_version": "1.0",
  "workspace_id": "demo-workspace",
  "engagement_id": "demo-engagement",
  "producer": "fixture",
  "producer_version": "0.1.0",
  "external_id": "fixture-001",
  "observed_at": "2026-12-14T00:00:00Z",
  "kind": "component_inventory",
  "asset_ref": "demo-asset",
  "data": {"component": "example-library", "version": "1.0.0"},
  "classification": "internal",
  "review_status": "unreviewed",
  "idempotency_key": "fixture-001-v1"
}
```

`created_at` e `imported_at` são gerados pelo servidor e não fazem parte do envelope do produtor; se enviados, são ignorados com warning. Servidor deriva `producer` autorizado da identidade, valida campos e não confia no status/classificação arbitrários; mesmo key+digest retorna resultado anterior; key+digest distinto gera conflito. UUIDs reais exigidos em implantação (IDs legíveis acima apenas ilustrativos). Evolução de schema via campos opcionais compatíveis; mudança breaking requer major version e janela de migração.

## 10. Segurança e threat model

| Ameaça | Controle obrigatório | Verificação |
|---|---|---|
| Vazamento cross-workspace | Grants por operação, ACL, RLS, FK compostas, cache segregado | Matriz A/B de leitura, busca, joins, IDs, export e revogação |
| Prompt injection indireta | Texto tratado como dado, metadados separados, sem execução/shell, permissão fora do LLM | Corpus adversarial com instruções falsas; nenhuma mudança de estado não autorizada |
| Prompt injection persistente via memória (memory poisoning) | `author_kind` derivado pelo servidor; notas de agentes fora de `get_context` e da busca até revisão humana (padrão); modo permissivo só por configuração explícita e auditada; sem promoção automática; tombstone de nota | Agente exposto a conteúdo hostil grava nota; outro agente não a recupera no modo padrão; no modo permissivo ela aparece marcada; payload com `author_kind` forjado é ignorado; nenhuma mudança de policy |
| Ressurreição de dados por restore | `deletion_ledger` fora do escopo do backup; reconciliação obrigatória antes de `/readyz` | Backup anterior a uma exclusão é restaurado: objeto excluído, grant revogado e chave destruída permanecem inacessíveis |
| Corpus poisoning | Registry e trust tiers, revisão de fontes, versão/hash, quarantine e rollback | Fonte alterada, revisão malformada, comparação de releases |
| SSRF no ingestion worker | Destinos aprovados, egress restrito, resolver e validar conexões/redirects, sem URLs arbitrárias pelo agente | Testes controlados de destinos bloqueados e redirecionamento |
| Token theft/confused deputy | Audiences, scopes mínimos, TTL, rotação, revogação, sem passthrough | Token expirado, issuer/audience errados, grant revogado |
| SQL/argument injection | SQL parametrizado, schema validation, nenhum executor de comandos | Fuzzing dos próprios parsers e contratos em CI |
| DoS e resource exhaustion | Quotas, limites de payload, pool, timeouts, backpressure | Carga acima do limite, jobs interrompidos, blobs inválidos |
| Secrets/PII em evidências | Redação, classificação, autorização, criptografia em repouso com chave por workspace e rotação, logs sem conteúdo | Fixtures sintéticas com segredos, verificação de logs/cache |
| Supply chain | Dependências/digests pinados, SBOM, assinatura, scan de dependências | CI de release e verificação de artefato |
| Alteração de trilha | Auditoria append-only para role app, export controlado, hashes e checkpoints externos quando necessário | Mutação negada, restore e verificação de integridade |

**Política:** deny-by-default, least privilege, sem root, sem Docker socket, filesystem read-only salvo volumes necessários, `cap_drop: ALL`, `no-new-privileges`, seccomp padrão reforçado conforme perfil. API sem acesso ao admin plane. Administradores usam identidade individual, MFA no IdP quando disponível. Não persistir conteúdo de query/resultado em logs, traces ou métricas por padrão; nenhuma dimensão de métrica com alvo/usuário cru. Segredos fora do Git e dos arquivos de configuração públicos.

### 10.1 Retenção e privacidade

Corpus público: conforme licença, versão e política de fonte. Memória operacional: opt-in por workspace, prazo inicial proposto de 90 dias para observações não revisadas; 180 dias para metadados de auditoria; prazo de evidência definido pelo contrato e legislação aplicável. Administrador pode ajustar dentro da política. Revogação de acesso imediata; remoção lógica imediata, purge operacional em até 24h como alvo, e expiração de backups em até 30 dias salvo retenção legal/contratual documentada. Enquanto um backup não expira, dados excluídos podem existir nele; a garantia é que nunca voltem a ser servidos, por causa da reconciliação pós-restore (§12.4). Crypto-shredding cobre só os objetos cifrados (§6). Legal hold explícito. Não prometer retenção zero: a finalidade central é memória deliberada. Não ingerir segredos ou dados pessoais sem necessidade/base de tratamento. Revisar LGPD e acordos de cliente antes de uso real.

## 11. Repositório proposto

```text
third-brain-sec/
├── cmd/
│   ├── thirdbrain/          # MCP HTTP / stdio
│   ├── thirdbrain-worker/   # ingestion jobs
│   └── thirdbrainctl/       # privileged administration
├── internal/
│   ├── config/
│   ├── transport/mcp/
│   ├── auth/
│   ├── policy/
│   ├── knowledge/
│   ├── retrieval/
│   ├── embeddings/
│   ├── intelligence/
│   ├── memory/
│   ├── evidence/
│   ├── ingestion/
│   ├── storage/postgres/
│   └── observability/
├── contracts/v1/            # JSON Schema + fixtures
├── adapters/               # isolated integration clients
├── migrations/
├── config/examples/
├── evals/                   # synthetic and licensed benchmark corpus
├── tests/integration/
├── deploy/compose/
├── docs/adr/
├── docs/runbooks/
├── .github/workflows/
├── Dockerfile
├── go.mod
├── go.sum
├── SECURITY.md
├── THREAT-MODEL.md
├── LICENSE                  # decide after dependency/license review
└── README.md
```

Manter domínio independente do SDK MCP e do SQL concreto. Interfaces finas por boundary, sem abstração genérica de tudo. `context.Context` propagado em I/O, cancelamento em job e timeout; logger estruturado com redaction. Migrations executadas por role separada, uma vez por release, com estratégia expand/contract; API readiness exige schema compatível.

## 12. Deploy e operação

### 12.1 Perfis

- **Dev:** Go + PostgreSQL/pgvector em Compose + embedding local; corpus de fixtures; autenticação local restrita. Nenhum dado de cliente.
- **Single-node production:** API, worker, DB e provider local em rede privada, TLS no ingress, volumes persistentes e backup criptografado off-host. Object storage local privado ou S3-compatible. Ponto único de falha documentado.
- **Scale-out:** réplicas stateless de API conforme protocolo negociado, workers horizontais com leases, Postgres gerenciado/replicado, armazenamento compartilhado privado. Se perfil MCP legado requer estado, testar afinidade/roteamento e recuperação; não presumir stateless por configuração.

Inicialmente dimensionar piloto como hipótese: 4–8 vCPU, 16 GB RAM e SSD com pelo menos 100 GB livres; provider pode demandar recursos adicionais conforme modelo e tamanho do corpus. CPU-only é objetivo, não desempenho garantido. Nenhuma necessidade de GPU dedicada até medição. Se aproveitar servidor próprio, separar dados sensíveis de labs e redes experimentais. Custos de energia, storage, manutenção e inferência existem mesmo sem assinatura.

### 12.2 Configuração de referência (não executável; decisões a preencher em M0)

```yaml
profile: production-private
mcp:
  transport: streamable-http
  path: /mcp
  bind: private-interface
  max_response_bytes: 32768
auth:
  mode: oidc
  issuer: ${OIDC_ISSUER}
  audience: ${MCP_RESOURCE_URI}   # identificador canônico do recurso MCP, ex.: https://tbs.internal.example/mcp
memory:
  agent_notes:
    review_required: true
    include_unreviewed_in_context: false
    auto_promote: false
storage:
  postgres_dsn_file: /run/secrets/postgres_dsn
  object_store: private
retrieval:
  mode: hybrid
  top_k_default: 8
  top_k_max: 20
  embedding_provider: local
  query_deadline_ms: 3000
ingestion:
  concurrency: 2
  max_attempts: 5
  egress: approved_sources_only
privacy:
  log_query_content: false
  log_result_content: false
  audit_retention_days: 180
```

Campos são proposta de configuração, não recurso já implementado. Rejeitar config inválida no startup. Secrets por arquivo/mecanismo do runtime; não expandir strings de config em shell.

### 12.3 SLOs e budgets (targets de piloto, não benchmarks)

| Indicador | Target / condição inicial |
|---|---|
| Disponibilidade MCP | Single-node: 99,0% mensal (~7,3 h/mês de orçamento, compatível com um evento de restore dentro do RTO), excluída manutenção programada explicitamente registrada. 99,5% só com perfil scale-out e failover testado |
| Busca lexical p95 | ≤ 250 ms com 100k chunks, 10 RPS, 8 vCPU/16 GB, corpus e queries definidos no benchmark |
| Busca híbrida p95 | ≤ 1,5 s com mesmo workload, embedding local aquecido; medir cold start separadamente |
| Ingestão | p95 de publicação ≤ 30 min para lote de 1.000 chunks, sem violar SLO de leitura |
| Freshness | CVE List dentro de 12h a partir do M2; NVD/KEV dentro de 12h quando fonte disponível; OSV dentro de 24h; stale explicitamente marcado |
| Segurança | Zero vazamento nos testes cross-tenant; nenhuma ação de rede em alvos por TBS |
| Qualidade do sistema | Recall@8 contra relevância humana ≥ 0,85 no gold set de ≥ 100 consultas; nDCG@8 ≥ 0,75 (alinhado a `top_k_default`); Recall@20 reportado como diagnóstico; metas revisáveis após baseline |
| Qualidade do índice | ANN Recall@8 = \|ANN₈ ∩ Exact₈\| / \|Exact₈\| ≥ 0,90, com ANN e busca exata executadas sobre exatamente o mesmo conjunto autorizado (mesmos filtros, mesmo principal), medido também em workspaces pequenos |
| Proveniência | 100% dos resultados servidos têm ID de revisão e referência de fonte válidos |
| Recovery | RPO ≤ 24h, RTO ≤ 4h no single-node; verificar restaurando backup |

Indicadores precisam de corpus, hardware, modelo, filtros, cardinalidade de workspaces, concorrência, cache state e dataset registrados. Load test com corpus de 10k, 100k e 500k chunks, resultados frios/quentes e tenants pequenos/grandes. Não extrapolar SLO para workloads não testados.

### 12.4 Observabilidade e falhas

Health endpoints internos: `/livez` para processo, `/readyz` para DB/migração/auth; provider de embeddings degradado permite perfil lexical com warning, desde que policy e DB íntegros. Sem readiness se não for possível aplicar autorização. Métricas: `mcp_requests_total{tool,outcome}`, `mcp_request_duration_seconds{tool}`, `retrieval_duration_seconds{mode}`, `retrieval_degraded_total`, `ingest_jobs_total{state}`, `ingest_queue_age_seconds`, `source_last_success_timestamp{source_kind}`, `db_pool_in_use`, `policy_denials_total{reason}`, `backup_last_success_timestamp`. Sem IDs de workspace, query, ativo ou usuário em labels. OpenTelemetry com redaction de atributos, Prometheus e Grafana opcionais. Alertas de erro elevado, fila envelhecida, freshness, disk e backup vencido.

Runbooks: DB indisponível (fail closed), embedding indisponível (lexical explicitamente degradado), fonte inválida (quarentena e mantém última revisão válida), token comprometido (revogar, invalidar caches, investigar), documento contaminado (tombstone, rollback, revisão de evidências), restore (DB + manifest de blobs verificados + reconciliação). Worker deve drenar/cancelar com lease expirável; jobs retomados idempotentemente, e resultado com `lease_generation` obsoleto é descartado.

**Reconciliação pós-restore:** o `deletion_ledger` é gravado na mesma transação da exclusão/revogação e replicado de forma contínua (ou em intervalo menor que o RPO) para armazenamento separado do backup do banco principal: append-only, off-host, só identificadores e digests. Após um restore, o serviço sobe com `/readyz` negativo e sem aceitar tráfego MCP até: (1) reaplicar todas as entradas do ledger posteriores ao ponto de restore (tombstone/purge de documentos, chunks, embeddings, notas e observações; revogação de grants e credenciais; marcação de chaves destruídas); (2) invalidar caches e cursores; (3) verificar que nenhum objeto do ledger é servível. Se o ledger estiver indisponível ou inconsistente, o restore falha fechado.

Backup diário e teste de restore em ambiente isolado antes de go-live e periodicamente.

**Hipótese obrigatória H-LEDGER-01 (validar no M0):** existe uma janela entre o commit local da exclusão e a persistência da entrada no armazenamento externo. Se o banco for perdido nessa janela, um restore pode ressuscitar o objeto. Candidato A (outbox transacional):
1. A intenção de exclusão é gravada em uma outbox local, na mesma transação da ação; o objeto deixa de ser servível imediatamente.
2. Um publicador grava a entrada no armazenamento externo e só marca a outbox como confirmada após o reconhecimento durável do destino.
3. A operação retorna `pending_durable` ao solicitante até essa confirmação; somente depois a exclusão é reportada como concluída.
4. Crash do publicador ou do PostgreSQL com WAL preservado: a intenção pendente sobrevive e é reprocessada antes de `/readyz`.

**Limite conhecido do candidato A:** se o banco for perdido definitivamente antes da replicação e o restore vier de um backup anterior ao commit, a outbox também volta vazia. A exclusão e a intenção desaparecem juntas. A outbox garante consistência local, não durabilidade entre dois sistemas independentes.

Candidato B (intenção externa primeiro), a avaliar: gravar a intenção no armazenamento externo e aguardar confirmação durável **antes** de efetivar a exclusão local; a reconciliação reaplica intenções externas de forma idempotente, inclusive as que não chegaram a ser efetivadas localmente. Custo: a exclusão passa a depender da disponibilidade do armazenamento externo (falha fechada: sem confirmação externa, a exclusão não é aceita, mas o objeto pode ser bloqueado localmente para leitura). A escolha entre A, B ou outra alternativa sai de ADR baseada no experimento.

Cenários obrigatórios do M0.09:

| Cenário | Resultado esperado |
|---|---|
| Crash do publicador | Outbox reprocessada; exclusão reaplicada |
| Crash do PostgreSQL com WAL preservado | Intenção recuperada após recovery |
| Perda definitiva do banco antes da replicação externa | Falha fechada ou recuperação da intenção por mecanismo externo; nunca ressurreição silenciosa |
| Perda do banco após confirmação externa | Exclusão reaplicada pela reconciliação |
| Ledger externo indisponível | Serviço não fica ready após restore; exclusões novas ficam em `pending_durable` |
| Publicação duplicada | Operação idempotente, sem efeito colateral |

## 13. Testes, avaliação e CI/CD

- Unit: regras de domínio, filtros, normalização, schemas, idempotência, ranking e cancelamento.
- Integration: Postgres real com RLS, migrações, storage, provider fake/local, concorrência e exclusão/reindexação.
- MCP conformance: discovery/lifecycle, ferramentas, recursos, schema e erros para cada revisão/cliente suportado; stdio sem saída indevida. Autorização de cada chamada.
- E2E: fonte sintética → ingestão → busca com citação → importação autorizada → consulta por outro cliente autorizado → revogação → negação. Segundo workspace verifica ausência de dados.
- Retrieval sob filtro: workspace pequeno (ex.: 0,1–1% dos chunks) dentro de corpus grande; ANN Recall@8 contra busca exata sobre o mesmo conjunto autorizado, com e sem iterative scan e nas versões de pgvector da matriz; nenhuma consulta válida retorna vazio por efeito de pós-filtragem; consulta privada nunca usa índice do corpus público.
- Restore: backup anterior a exclusões, revogações e destruição de chave é restaurado; após reconciliação nada disso volta a ser servido; com ledger indisponível o serviço não fica ready.
- Concorrência: worker com lease expirado não consegue confirmar resultado; revisão de observação e idempotência são atômicas sob requisições paralelas.
- Embeddings: nenhum chunk publicado excede `max_seq_length` do modelo (contagem pelo tokenizer do modelo).
- Security: parser fuzzing com inputs sintéticos, prompt injection no corpus, memory poisoning via `save_note` (incluindo `author_kind` forjado), enumeração por diferença de erro/tempo, cursor adulterado ou reutilizado após revogação, credencial stdio revogada com processo ativo, revogação, cross-tenant, rate limit, segredos em logs, autorização de evidência, URL/redirect policy.
- Eval set: consultas por IDs exatos, PT-BR/EN, ambiguidade de produto, versões, fonte stale, negativos e no-answer. Rotular relevância por revisão e comparar lexical/exato/híbrido. Sem material restrito de terceiros. Avaliar hallucination da síntese separadamente do retrieval quando um cliente usa LLM.
- CI: format, lint, `go test`, race detector, vet, static analysis, dependency vulnerability checks, secret detection, SBOM, build multiarch se suportado, integration/E2E e scan de imagem. Bloquear releases com vulnerabilidades críticas/altas não mitigadas conforme policy, ou exceção documentada com prazo/owner. Pin actions/deps. Verificar artefato e executar smoke test após deploy.
- Performance: registrar baseline de carga, perfil CPU/heap, `EXPLAIN ANALYZE` em fixtures executado pela role de aplicação com RLS ativo, tempo de embeddings, recall por filtro, memória e tamanho de índice. Não confundir medição de consulta única aquecida com p95 de produção.

## 14. Roadmap e critérios de saída

| Milestone | Entrega | Critério de saída |
|---|---|---|
| M0 — ADR spike | Go SDK e compatibilidade ARTEX, Postgres/pgvector, embedding local multilíngue, dataset sintético PT/EN, matriz de versões | MCP consulta bem-sucedida em 2 clientes incluindo ARTEX ou fallback documentado; baseline reproduzível; modelo de embedding escolhido pelo gold set com `max_seq_length` registrado; planos das consultas críticas avaliados com a role real de aplicação, RLS ativo, buffers e cardinalidades representativas, sem enfraquecer o isolamento; latência e recall medidos contra os budgets (metas, não bloqueantes); ANN Recall@8 contra exato medido em workspace pequeno; pgvector 0.8.x vs 1.0.0 comparados; decisões de versão e segurança registradas. Critérios detalhados no Anexo A, que prevalece. |
| M1 — Secure foundation | Repo, config, auth (OIDC e credencial stdio), ACL/RLS, migrações, CLI, health, CI | Dois workspaces isolados; testes negativos incluindo enumeração e cursor adulterado; stdio sem credencial não inicia; pipeline verde; nenhum secret em logs |
| M2 — Knowledge core | Registry, Markdown, versionamento, FTS em três ramos, vector retrieval com corpora separados, fontes e citações, conector CVE List básico e `thirdbrain_get_advisory` por identificador | Gold set inicial; proveniência integral; dedup, tombstone e fencing verificados; busca lexical degradada testada; freshness CVE List medida |
| M3 — Shared memory | Observações com revisões, notas (padrão restritivo para agentes), evidências cifradas, findings via CLI, idempotência, enriquecimento NVD/KEV/OSV, `match_inventory`, `deletion_ledger` e reconciliação pós-restore | E2E de importação e consumo por principal autorizado; memory poisoning testado; versão incerta retorna unknown; retenção, revogação, crypto-shredding (escopo §6) e restore com reconciliação testados |
| M4 — Ecosystem adoption | Adaptador ARTEX, importação piloto AnarCry, documentação de clientes | Contratos congelados v1; integração sem modificar engines; backpressure e falhas isoladas; verificação de licenças |
| M5 — Production gate | Deploy privado, SLO/evals, restore, threat model, runbooks e revisão | Checklist DoD aprovado; SLOs medidos; restore real; achados críticos/altos resolvidos ou aceitos formalmente |
| M6 — Evolution | Haunter, adaptadores adicionais, scaling por evidência, portal curadoria opcional | Cada expansão tem ADR, threat model e critérios de aceitação; sem regressão de isolamento |

Sem datas fictícias. Cada milestone é aprovado por evidências, não por passagem de tempo. Estimativa de esforço depende de equipe e escopo real; reavaliar em M0. Priorizar M1/M2 antes de interface visual ou conectores numerosos.

## 15. Definition of Done — production gate

- [ ] SDK e protocolo fixados e testados nos clientes realmente usados.
- [ ] Contratos de schemas e compatibilidade de adapters documentados.
- [ ] AuthN, ACL, RLS, revogação e testes cross-workspace passam.
- [ ] Zero execução arbitrária, Docker socket ou egress a alvos via núcleo.
- [ ] Corpus revisado quanto a licença, proveniência e remoção.
- [ ] Busca híbrida medida contra baseline, metas de qualidade e latência verificadas, incluindo recall sob filtro de workspace pequeno.
- [ ] Planos de consulta críticos avaliados com a role de aplicação e RLS ativo, cumprindo budgets; nenhuma função marcada `LEAKPROOF` sem revisão de segurança.
- [ ] ANN Recall@8 contra busca exata atende a meta, inclusive em workspaces pequenos.
- [ ] Nenhum chunk excede a janela do modelo de embedding; manifesto do modelo completo e fixado.
- [ ] Notas de agentes fora do contexto por padrão; modo permissivo só por configuração explícita, testado.
- [ ] Restore de backup anterior a exclusões testado com reconciliação via `deletion_ledger`; nada excluído ou revogado volta a ser servido.
- [ ] Dados de cliente, queries e evidência fora de logs e traces por padrão.
- [ ] Backups, restore, purge e política de retenção testados.
- [ ] Migração, rollback e deploy smoke test documentados e exercitados.
- [ ] SBOM, assinatura e security checks de release passam conforme policy.
- [ ] Runbooks, dashboards/alertas mínimos e responsáveis definidos.
- [ ] Revisão de segurança independente ou revisão por pares antes de exposição externa.
- [ ] Limitações do produto, perfil de implantação e risco residual aceitos explicitamente.

## 16. Riscos, decisões abertas e não promessas

| Risco/decisão | Mitigação / próximo passo |
|---|---|
| Sobreposição com company memory e skills do ARTEX | Inventariar responsabilidades e proprietários; TBS é memória durável/retrieval; ARTEX é orquestração. |
| APIs atuais dos projetos não auditadas | Inspecionar versões e fixtures reais em M0; adaptar sem romper contratos existentes. |
| Modelo de embeddings e idioma | Modelo multilíngue obrigatório; avaliar pelo gold set PT/EN; fixar revisão, licença, dimensão e `max_seq_length`, sem dependência externa obrigatória. |
| Pós-filtragem do ANN | Busca exata no corpus privado; iterative scan no público; teste de recall sob filtro no CI. |
| RLS degradando planos | `EXPLAIN ANALYZE` com role real no M0 e em regressão de performance; predicado explícito de workspace na aplicação. |
| Memória envenenada por agentes | Trust tier, revisão, modo estrito por workspace e tombstone de notas. |
| Escolha Go vs Python | Go é recomendação, não resultado de benchmark; spike mínimo antes de congelar. |
| PostgreSQL/pgvector e versões | Escolher releases estáveis compatíveis e pinadas após matriz de versões; não seguir `latest`. |
| Licença do repositório | AGPL-3.0 é candidata coerente com alguns projetos Effront, mas depende de decisão do autor e revisão das dependências/corpus. |
| Curadoria custa trabalho | Começar pequeno e confiável; revisão incremental, não volume de documentos como meta. |
| RAG não é verdade | Citações, datas, confiança calibrada, evidência contraditória e revisão humana. |
| Single-node não é HA | Documentar SLA e falha única; evoluir só se uso justificar. |
| Controle de acesso externo | Gateway não substitui autorização do TBS; não encaminhar tokens indevidamente. |

## Anexo A — Plano do M0 (Architecture Validation Spike)

O M0 constrói o menor sistema capaz de provar que as decisões arquiteturais funcionam: servidor MCP em Go, somente leitura, com identidade, policy e busca híbrida sobre PostgreSQL (RLS, FTS, pgvector) e embeddings locais via ONNX Runtime, exercitado por um cliente MCP de referência e pelo ARTEX, mais uma suíte de avaliação (latência, recall, isolamento, memória, recuperação de falhas). Não é a implementação do produto.

### A.1 Pacotes de trabalho

| ID | Spike | Entrega esperada |
|---|---|---|
| M0.01 | MCP SDK | Servidor mínimo em Go, Streamable HTTP e stdio |
| M0.02 | ARTEX | Matriz de compatibilidade real (versões de protocolo, transporte, auth) |
| M0.03 | PostgreSQL | Schema experimental com RLS, corpora público/privado separados |
| M0.04 | pgvector | Comparativo 0.8.x vs 1.0.0 com GUCs explícitos |
| M0.05 | Embeddings | Comparativo multilingual-e5-small, multilingual-e5-base e BGE-M3; manifesto do modelo |
| M0.06 | FTS | Três ramos (`portuguese`, `english`, `simple_unaccent`) e identificadores normalizados |
| M0.07 | Hybrid retrieval | Consolidação lexical, RRF e proveniência |
| M0.08 | Evaluation suite | Gold set PT/EN e harness de benchmark reproduzível |
| M0.09 | Failure testing | Isolamento, revogação (incluindo stdio) e durabilidade (H-LEDGER-01) |
| M0.10 | Architecture decision | Relatório experimental e ADRs definitivos |

### A.2 Benchmarks em etapas

A combinação completa de parâmetros (3 corpora × 3 modelos × 4 modos de retrieval × 4 níveis de RPS × 3 seletividades × 2 estados de cache × 3 idiomas × 2 modos de ingestão) daria 5.184 cenários, inviável num spike em CPU. O benchmark é feito em três etapas, cada uma fixando o que a anterior decidiu. Seletividade de workspace (0,1%, 1%, 10%) e idioma (PT-BR, EN, misto) são estratos medidos dentro de cada etapa, não eixos multiplicados.

| Etapa | Objetivo | Varia | Fixa | Saída |
|---|---|---|---|---|
| 1 — Modelo | Escolher o embedding | 3 modelos; lexical, exato e híbrido | Corpus de 10k chunks, pgvector 0.8.x, 1 RPS, cache warm | Recall@8, nDCG@8, RAM, throughput de ingestão, latência de embedding; modelo vencedor |
| 2 — Escala e índice | Validar retrieval em volume | Corpus 10k/100k/500k; lexical, exato, HNSW, híbrido; pgvector 0.8.x vs 1.0.0 | Modelo vencedor, 1 RPS | Latência por modo, ANN Recall@8 vs exato (por seletividade), tamanho de índice, tempo de build |
| 3 — Carga | Validar budgets no ponto de operação | 1/5/10/20 RPS; cold/warm; ingestão concorrente on/off | Modelo, versão pgvector e modo de índice escolhidos; corpus de 100k (e 500k se a etapa 2 indicar) | p95/p99, saturação de pool, impacto da ingestão na leitura |

Total esperado: algumas dezenas de execuções. Corpus e conjunto de consultas idênticos entre modelos e versões. Cada execução registra hardware, dataset, versões, configurações, seeds e resultados brutos, para reprodução.

### A.2.1 Organização do código do spike

O código do M0 é experimental e fica isolado da estrutura definitiva (§11), para não virar produção por acidente:

```text
third-brain-sec/
├── docs/
│   ├── Third-Brain-Sec-PRD-v2.1.1.md
│   └── adr/
├── experiments/m0/{mcp,artex,postgres,pgvector,embeddings,retrieval,durability,benchmarks}/
├── evals/{corpus,queries,qrels,manifests}/
├── reports/m0/{raw/,environment.json,M0-SPIKE-REPORT.md}
├── deploy/compose/
├── Makefile
└── README.md
```

Ordem sugerida: M0.01 → M0.02 → M0.03 → M0.05 → M0.06 → M0.04 → M0.07 → M0.08 → M0.09 → M0.10. O gold set (M0.08) e os testes de durabilidade (M0.09) podem começar em paralelo aos primeiros experimentos.

### A.3 Critérios de saída do M0

O PRD define os SLOs como metas de piloto, revisáveis após baseline e verificadas no M5. Por isso o M0 separa propriedades da arquitetura (bloqueantes) de metas de desempenho e qualidade (medidas).

**Bloqueantes — o M0 não termina sem eles:**

- [ ] MCP funcional em dois clientes, incluindo ARTEX ou fallback documentado.
- [ ] Zero vazamento entre workspaces na matriz A/B (leitura, busca, IDs, cursores, cache).
- [ ] 100% dos resultados com revisão e referência de fonte válidas.
- [ ] Zero truncamento silencioso de chunks pelo modelo escolhido.
- [ ] Consultas privadas nunca usam índice do corpus público.
- [ ] Revogação efetiva em HTTP e stdio com processo ativo.
- [ ] H-LEDGER-01: os seis cenários do §12.4 executados, sem ressurreição silenciosa em nenhum deles, e ADR registrada com o mecanismo escolhido.

**Medidos — registrados com baseline reproduzível, sem reprovação automática:**

| Indicador | Meta do PRD | Critério no M0 |
|---|---|---|
| Lexical p95 | ≤ 250 ms (100k chunks, 10 RPS) | Medido; caminho plausível até a meta |
| Híbrido p95 | ≤ 1,5 s | Medido; caminho plausível até a meta |
| ANN Recall@8 vs exato | ≥ 0,90 | Medido por seletividade e versão de pgvector |
| Recall@8 vs relevância humana | ≥ 0,85 | Medido no gold set inicial |
| nDCG@8 | ≥ 0,75 | Medido no gold set inicial |

Um indicador medido muito distante da meta, sem caminho plausível, abre revisão da ADR correspondente (por exemplo ADR-003 ou ADR-004), não reprova o M0 automaticamente.

### A.4 Status do projeto

| Fase | Status |
|---|---|
| PRD v2.1.1 | Congelado |
| M0 — Architecture Validation Spike | Liberado |
| M1 — Secure Foundation | Condicionado ao M0 |
| M2–M6 | Planejados conforme §14 |

## 17. Referências e rastreabilidade

Materiais fornecidos pelo autor:
- `third-brain-sec-architecture.md`: seções 1–6, arquitetura original e exemplos.
- `MIND ofjaaah · O recon do ofjaaah dentro do seu agente de IA.html`: seções `whatis`, `gets`, `knowledge`, `pricing`, `faq` do snapshot local.
- Contexto anterior dos projetos Effront (incluindo desenho Haunter/ARTEX e QProxy), usado como orientação, não como validação de repositórios atuais.

Referências técnicas consultadas em 2026-12-14:
- MCP Go SDK: https://github.com/modelcontextprotocol/go-sdk
- Lifecycle e compatibilidade de protocolo no SDK: https://github.com/modelcontextprotocol/go-sdk/blob/main/docs/protocol.md
- MCP — documentação e especificação (incluindo autorização): https://modelcontextprotocol.io/specification/
- CVE List V5 (CVE Program): https://github.com/CVEProject/cvelistV5
- pgvector 1.0.0 (2026-12-08), changelog: https://github.com/pgvector/pgvector/blob/master/CHANGELOG.md · https://pgxn.org/dist/vector/1.0.0/
- pgvector — índices e pesquisa híbrida: https://github.com/pgvector/pgvector
- PostgreSQL — row security: https://www.postgresql.org/docs/current/ddl-rowsecurity.html
- NVD Vulnerability API: https://nvd.nist.gov/developers/vulnerabilities
- CISA KEV data mirror oficial: https://github.com/CISAGov/kev-data
- OSV data sources: https://google.github.io/osv.dev/data/

Fontes candidatas adicionais citadas para avaliação de licença e integração (não validadas nesta revisão): https://www.cve.org/ · https://cwe.mitre.org/ · https://owasp.org/ · https://attack.mitre.org/ · https://github.com/advisories

---

**Decisão proposta:** aprovar a v2.1.1 como Architecture Freeze Candidate e iniciar o spike M0. Novas mudanças no PRD só com evidência experimental. Não declarar o produto production-ready antes do M5. O primeiro incremento útil é um MCP com pesquisa citável em corpus próprio e isolamento validado, não um scanner genérico. Third Brain Sec é a inteligência; ARTEX orquestra; as ferramentas executam suas funções independentes dentro de suas próprias fronteiras autorizadas.
