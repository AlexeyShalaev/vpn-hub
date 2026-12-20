"""Keep independent, bounded monitoring snapshots. No backfill or external work."""

import sqlalchemy as sa
from alembic import op
from sqlalchemy.dialects.postgresql import JSONB

revision = "e453b8dc231a"
down_revision = "f326cad81b45"
branch_labels = None
depends_on = None

_COLUMNS = ("probe_evidence", "service_evidence", "vpn_reports")


def upgrade() -> None:
    for name in _COLUMNS:
        op.add_column("servers", sa.Column(name, sa.JSON().with_variant(JSONB, "postgresql"), nullable=True))


def downgrade() -> None:
    for name in reversed(_COLUMNS):
        op.drop_column("servers", name)
