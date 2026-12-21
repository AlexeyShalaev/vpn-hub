"""Bounded observation history for owners. No backfill."""

import sqlalchemy as sa
from alembic import op
from sqlalchemy.dialects.postgresql import JSONB

revision = "119de45f139a"
down_revision = "e453b8dc231a"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.add_column("servers", sa.Column("network_notes", JSONB()))
    op.create_table(
        "server_observations",
        sa.Column("id", sa.String(32), primary_key=True),
        sa.Column("server_id", sa.String(32), sa.ForeignKey("servers.id", ondelete="CASCADE"), nullable=False),
        sa.Column("owner_user_id", sa.String(32), nullable=False),
        sa.Column("at", sa.Float(), nullable=False),
        sa.Column("stage", sa.String(16), nullable=False),
        sa.Column("source", sa.String(32), nullable=False),
        sa.Column("protocol", sa.String(32)),
        sa.Column("transport", sa.String(24)),
        sa.Column("result", sa.String(24), nullable=False),
        sa.Column("reason", sa.String(48), nullable=False),
        sa.Column("latency_ms", sa.Integer()),
        sa.Column("run_id", sa.String(64)),
        sa.Column("client_report", JSONB()),
        sa.UniqueConstraint("server_id", "owner_user_id", "run_id", name="server_observations_run_uq"),
    )
    op.create_index("server_observations_scope_idx", "server_observations", ["server_id", "owner_user_id", "at"])
    op.create_index("server_observations_at_idx", "server_observations", ["at"])


def downgrade() -> None:
    op.drop_table("server_observations")
    op.drop_column("servers", "network_notes")
