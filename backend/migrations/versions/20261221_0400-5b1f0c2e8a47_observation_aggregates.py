"""Hourly observation aggregates, maintenance windows and the owner's preferred backup.

Additive. Existing one-hour maintenance marks become windows; observation rows stay untouched, so a
downgrade keeps every detailed observation and the old code still reads them.
"""

import sqlalchemy as sa
from alembic import op
from sqlalchemy.dialects.postgresql import JSONB

revision = "5b1f0c2e8a47"
down_revision = "5b7e2c9d4a13"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.add_column(
        "servers",
        sa.Column(
            "preferred_backup_id",
            sa.String(32),
            sa.ForeignKey("servers.id", ondelete="SET NULL", name="servers_preferred_backup_id_fkey"),
        ),
    )
    op.create_table(
        "server_observations_hourly",
        sa.Column("id", sa.String(32), primary_key=True),
        sa.Column("server_id", sa.String(32), sa.ForeignKey("servers.id", ondelete="CASCADE"), nullable=False),
        sa.Column("owner_user_id", sa.String(32), nullable=False),
        sa.Column("bucket", sa.BigInteger(), nullable=False),
        sa.Column("source", sa.String(32), nullable=False),
        sa.Column("stage", sa.String(16), nullable=False),
        sa.Column("protocol", sa.String(32), nullable=False, server_default=""),
        sa.Column("transport", sa.String(24), nullable=False, server_default=""),
        sa.Column("attempts", sa.Integer(), nullable=False),
        sa.Column("successes", sa.Integer(), nullable=False),
        sa.Column("failures", sa.Integer(), nullable=False),
        sa.Column("degraded", sa.Integer(), nullable=False),
        sa.Column("window_mask", sa.SmallInteger(), nullable=False),
        sa.Column("success_mask", sa.SmallInteger(), nullable=False),
        sa.Column("failure_mask", sa.SmallInteger(), nullable=False),
        sa.Column("latency_count", sa.Integer(), nullable=False),
        sa.Column("latency_min", sa.Integer()),
        sa.Column("latency_max", sa.Integer()),
        sa.Column("latency_hist", JSONB()),
        sa.UniqueConstraint(
            "server_id",
            "owner_user_id",
            "bucket",
            "source",
            "stage",
            "protocol",
            "transport",
            name="server_observations_hourly_series_uq",
        ),
    )
    op.create_index("server_observations_hourly_bucket_idx", "server_observations_hourly", ["bucket"])
    op.create_table(
        "server_maintenance_windows",
        sa.Column("id", sa.String(32), primary_key=True),
        sa.Column("server_id", sa.String(32), sa.ForeignKey("servers.id", ondelete="CASCADE"), nullable=False),
        sa.Column("owner_user_id", sa.String(32), nullable=False),
        sa.Column("starts_at", sa.Float(), nullable=False),
        sa.Column("ends_at", sa.Float(), nullable=False),
    )
    op.create_index(
        "server_maintenance_windows_scope_idx",
        "server_maintenance_windows",
        ["server_id", "owner_user_id", "ends_at"],
    )
    op.execute(
        "INSERT INTO server_maintenance_windows (id, server_id, owner_user_id, starts_at, ends_at) "
        "SELECT id, server_id, owner_user_id, at, at + 3600 FROM server_observations "
        "WHERE result = 'changed' AND reason = 'maintenance'"
    )


def downgrade() -> None:
    op.drop_table("server_maintenance_windows")
    op.drop_table("server_observations_hourly")
    op.drop_column("servers", "preferred_backup_id")
