import os
from datetime import datetime, time, timedelta
from django.conf import settings
from django.core.management.base import BaseCommand, CommandError
from django.db import transaction
from django.utils import timezone
from booking.models import User, WeeklySchedule, FitnessClass


class Command(BaseCommand):
    help = 'Create repeatable, fictitious local demo accounts and 14 days of classes.'

    def handle(self, *args, **options):
        if not settings.DEBUG:
            raise CommandError('Demo seed is allowed only with DJANGO_DEBUG=1.')
        password = os.environ.get('FITDESK_SEED_PASSWORD')
        if not password or len(password) < 12:
            raise CommandError('Set FITDESK_SEED_PASSWORD to a local demo password (at least 12 characters).')
        with transaction.atomic():
            people = [('studio_admin', User.Role.ADMIN, 'Alex', 'Morgan'),
                      ('trainer_1', User.Role.TRAINER, 'Jordan', 'Reed'),
                      ('trainer_2', User.Role.TRAINER, 'Taylor', 'Lane'),
                      ('trainer_3', User.Role.TRAINER, 'Casey', 'Parker')]
            people += [(f'member_{i}', User.Role.MEMBER, f'Member {i}', 'Demo') for i in range(1, 6)]
            users = {}
            for username, role, first, last in people:
                user, created = User.objects.get_or_create(username=username, defaults={
                    'role': role, 'first_name': first, 'last_name': last,
                    'email': f'{username}@fitdesk.example', 'is_staff': role == User.Role.ADMIN,
                })
                if created:
                    user.set_password(password)
                    user.save(update_fields=['password'])
                elif user.role != role:
                    raise CommandError(f'Existing username {username} has another role; no changes made.')
                users[username] = user
            trainers = [users[f'trainer_{i}'] for i in range(1, 4)]
            for trainer in trainers:
                for day in range(7):
                    WeeklySchedule.objects.get_or_create(trainer=trainer, weekday=day,
                                                          start_time=time(8), end_time=time(18))
            today = timezone.localdate()
            first_day = today + timedelta(days=(7 - today.weekday()) % 7 or 7)
            for day in range(14):
                date = first_day + timedelta(days=day)
                start = timezone.make_aware(datetime.combine(date, time(9)))
                end = timezone.make_aware(datetime.combine(date, time(10)))
                FitnessClass.objects.get_or_create(title=f'Daily Flow {date.isoformat()}', starts_at=start,
                    defaults={'trainer': trainers[day % 3], 'ends_at': end, 'capacity': 12})
        self.stdout.write(self.style.SUCCESS('Demo seed ready: 1 admin, 3 trainers, 5 members, 14 classes.'))
