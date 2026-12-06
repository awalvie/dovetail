-- Loaded into a second database on PostgreSQL 15 and later only: older
-- servers do not know ON DELETE SET NULL (column list).

CREATE TABLE tenants (
    id bigint PRIMARY KEY
);

CREATE TABLE tenant_tickets (
    tenant_id bigint NOT NULL REFERENCES tenants (id),
    id        bigint NOT NULL,
    PRIMARY KEY (tenant_id, id)
);

CREATE TABLE tenant_replies (
    id        bigint PRIMARY KEY,
    tenant_id bigint NOT NULL,
    ticket_id bigint,
    FOREIGN KEY (tenant_id, ticket_id) REFERENCES tenant_tickets (tenant_id, id)
        ON DELETE SET NULL (ticket_id)
);
