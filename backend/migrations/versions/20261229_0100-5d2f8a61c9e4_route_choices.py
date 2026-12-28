"""What a person sends past the VPN, the same on all their devices."""

import sqlalchemy as sa
from alembic import op

revision = "5d2f8a61c9e4"
down_revision = "9c1d5a7e42b8"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.create_table(
        "route_choices",
        sa.Column("user_id", sa.String(length=32), nullable=False),
        sa.Column("revision", sa.Integer(), nullable=False),
        sa.Column("data", sa.Text(), nullable=True),
        sa.Column("changed_at", sa.Float(), nullable=False),
        sa.ForeignKeyConstraint(["user_id"], ["users.id"], ondelete="CASCADE"),
        sa.PrimaryKeyConstraint("user_id"),
    )


def downgrade() -> None:
    op.drop_table("route_choices")
