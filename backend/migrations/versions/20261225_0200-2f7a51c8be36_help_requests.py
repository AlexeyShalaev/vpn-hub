""" "Help me" from the app: one request per device and the answer to it."""

import sqlalchemy as sa
from alembic import op

revision = "2f7a51c8be36"
down_revision = "6e3b9d0c74fa"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.create_table(
        "help_requests",
        sa.Column("device_id", sa.String(32), sa.ForeignKey("devices.id", ondelete="CASCADE"), primary_key=True),
        sa.Column("at", sa.Float(), nullable=False),
        sa.Column("kind", sa.String(16), nullable=False),
        sa.Column("text", sa.Text(), nullable=False),
        sa.Column("seen", sa.JSON(), nullable=False),
        sa.Column("answer", sa.Text(), nullable=False),
        sa.Column("proposal", sa.JSON(), nullable=True),
        sa.Column("answered_at", sa.Float(), nullable=True),
        sa.Column("closed_at", sa.Float(), nullable=True, index=True),
        sa.Column("closed_by", sa.String(8), nullable=False),
    )


def downgrade() -> None:
    op.drop_table("help_requests")
