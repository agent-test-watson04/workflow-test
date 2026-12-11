from datetime import datetime, time, timedelta
from unittest.mock import patch
from django.core import mail
from django.core.management import call_command
from django.test import override_settings
from django.utils import timezone
from rest_framework.test import APITestCase
from booking.models import Booking, ClosedDay, FitnessClass, User, WeeklySchedule


@override_settings(EMAIL_BACKEND='django.core.mail.backends.locmem.EmailBackend')
class BookingAPITests(APITestCase):
    def setUp(self):
        self.admin = User.objects.create_user('admin_user', 'admin@example.test', 'test-password', role='admin')
        self.trainer = User.objects.create_user('trainer_user', 'trainer@example.test', 'test-password', role='trainer')
        self.other_trainer = User.objects.create_user('other_trainer', 'other@example.test', 'test-password', role='trainer')
        self.member = User.objects.create_user('member_user', 'member@example.test', 'test-password', role='member')
        self.other_member = User.objects.create_user('other_member', 'other-member@example.test', 'test-password', role='member')
        self.start = timezone.make_aware(datetime.combine(timezone.localdate() + timedelta(days=7), time(10)))
        self.end = self.start + timedelta(hours=1)
        for trainer in [self.trainer, self.other_trainer]:
            WeeklySchedule.objects.create(trainer=trainer, weekday=self.start.weekday(), start_time=time(9), end_time=time(17))
        self.fitness_class = FitnessClass.objects.create(title='Strength', trainer=self.trainer,
            starts_at=self.start, ends_at=self.end, capacity=1)

    def as_user(self, user):
        self.client.force_authenticate(user=user)

    def make_class(self, trainer=None, start=None, end=None):
        return {'title': 'Yoga', 'trainer': (trainer or self.trainer).pk,
                'starts_at': (start or self.start).isoformat(), 'ends_at': (end or self.end).isoformat(),
                'capacity': 8}

    def test_jwt_login_and_me(self):
        self.client.force_authenticate(user=None)
        self.assertEqual(self.client.get('/api/v1/classes/').status_code, 401)
        response = self.client.post('/api/v1/auth/token/', {'username': 'member_user', 'password': 'test-password'})
        self.assertEqual(response.status_code, 200)
        self.client.credentials(HTTP_AUTHORIZATION=f"Bearer {response.data['access']}")
        self.assertEqual(self.client.get('/api/v1/me/').data['role'], 'member')
        self.assertEqual(self.client.post('/api/v1/auth/refresh/', {'refresh': response.data['refresh']}).status_code, 200)

    def test_admin_creates_valid_class_and_rejects_non_trainer(self):
        self.as_user(self.admin)
        self.assertEqual(self.client.post('/api/v1/classes/', self.make_class(trainer=self.other_trainer)).status_code, 201)
        self.assertEqual(self.client.post('/api/v1/classes/', self.make_class(trainer=self.member)).status_code, 400)
        self.as_user(self.member)
        self.assertEqual(self.client.post('/api/v1/classes/', self.make_class(trainer=self.other_trainer)).status_code, 403)

    def test_rejects_outside_schedule_closed_day_overlap_and_cross_midnight(self):
        self.as_user(self.admin)
        early = self.start.replace(hour=8)
        self.assertEqual(self.client.post('/api/v1/classes/', self.make_class(start=early, end=early + timedelta(hours=1))).status_code, 400)
        self.assertEqual(self.client.post('/api/v1/classes/', self.make_class()).status_code, 400)
        midnight = self.start.replace(hour=23)
        self.assertEqual(self.client.post('/api/v1/classes/', self.make_class(start=midnight, end=midnight + timedelta(hours=2))).status_code, 400)
        self.fitness_class.cancelled = True
        self.fitness_class.save()
        ClosedDay.objects.create(date=timezone.localtime(self.start).date())
        self.assertEqual(self.client.post('/api/v1/classes/', self.make_class()).status_code, 400)
        self.as_user(self.member)
        self.assertEqual(self.client.post(f'/api/v1/classes/{self.fitness_class.pk}/book/').status_code, 400)

    def test_booking_capacity_duplicate_cancellation_and_rebooking(self):
        url = f'/api/v1/classes/{self.fitness_class.pk}/book/'
        self.as_user(self.member)
        self.assertEqual(self.client.post(url).status_code, 201)
        self.assertEqual(self.client.post(url).status_code, 400)
        self.as_user(self.other_member)
        self.assertEqual(self.client.post(url).status_code, 400)
        self.assertEqual(Booking.objects.filter(cancelled=False).count(), 1)
        self.assertEqual(self.client.get('/api/v1/bookings/').data, [])
        booking = Booking.objects.get(member=self.member)
        self.assertEqual(self.client.post(f'/api/v1/bookings/{booking.pk}/cancel/').status_code, 404)
        self.as_user(self.member)
        self.assertEqual(self.client.post(f'/api/v1/bookings/{booking.pk}/cancel/').status_code, 200)
        self.assertEqual(self.client.post(f'/api/v1/bookings/{booking.pk}/cancel/').status_code, 400)
        self.assertEqual(self.client.post(url).status_code, 201)
        self.assertEqual(Booking.objects.filter(member=self.member).count(), 1)

    def test_booking_rechecks_schedule_closed_day_and_past_class(self):
        self.as_user(self.member)
        url = f'/api/v1/classes/{self.fitness_class.pk}/book/'
        WeeklySchedule.objects.all().delete()
        self.assertEqual(self.client.post(url).status_code, 400)
        WeeklySchedule.objects.create(trainer=self.trainer, weekday=self.start.weekday(), start_time=time(9), end_time=time(17))
        ClosedDay.objects.create(date=timezone.localtime(self.start).date())
        self.assertEqual(self.client.post(url).status_code, 400)
        ClosedDay.objects.all().delete()
        self.fitness_class.starts_at = timezone.now() - timedelta(hours=2)
        self.fitness_class.ends_at = timezone.now() - timedelta(hours=1)
        self.fitness_class.save()
        self.assertEqual(self.client.post(url).status_code, 400)

    def test_reassignment_notifies_only_active_bookings_and_checks_schedule(self):
        Booking.objects.create(fitness_class=self.fitness_class, member=self.member)
        Booking.objects.create(fitness_class=self.fitness_class, member=self.other_member, cancelled=True)
        self.as_user(self.admin)
        WeeklySchedule.objects.filter(trainer=self.other_trainer).delete()
        url = f'/api/v1/classes/{self.fitness_class.pk}/reassign/'
        self.assertEqual(self.client.post(url, {'trainer': self.other_trainer.pk}).status_code, 400)
        WeeklySchedule.objects.create(trainer=self.other_trainer, weekday=self.start.weekday(), start_time=time(9), end_time=time(17))
        with self.captureOnCommitCallbacks(execute=True):
            response = self.client.post(url, {'trainer': self.other_trainer.pk})
        self.assertEqual(response.status_code, 200)
        self.assertEqual(response.data['trainer'], self.other_trainer.pk)
        self.assertEqual(len(mail.outbox), 1)
        self.assertEqual(mail.outbox[0].to, ['member@example.test'])
        self.assertIn('reassigned', mail.outbox[0].subject)
        self.as_user(self.trainer)
        self.assertEqual(self.client.post(url, {'trainer': self.trainer.pk}).status_code, 403)

    def test_cancel_class_notifies_booked_members_separately_and_blocks_booking(self):
        self.fitness_class.capacity = 3
        self.fitness_class.save()
        Booking.objects.create(fitness_class=self.fitness_class, member=self.member)
        Booking.objects.create(fitness_class=self.fitness_class, member=self.other_member)
        self.as_user(self.admin)
        with self.captureOnCommitCallbacks(execute=True):
            response = self.client.post(f'/api/v1/classes/{self.fitness_class.pk}/cancel/')
        self.assertEqual(response.status_code, 200)
        self.assertTrue(response.data['cancelled'])
        self.assertEqual(sorted(message.to[0] for message in mail.outbox), ['member@example.test', 'other-member@example.test'])
        self.as_user(self.member)
        self.assertEqual(self.client.post(f'/api/v1/classes/{self.fitness_class.pk}/book/').status_code, 400)
        booking = Booking.objects.get(member=self.member)
        self.assertEqual(self.client.post(f'/api/v1/bookings/{booking.pk}/cancel/').status_code, 200)

    def test_schedule_owner_and_closed_days_permissions_and_existing_class(self):
        self.as_user(self.trainer)
        url = '/api/v1/schedules/'
        self.assertEqual(self.client.post(url, {'trainer': self.other_trainer.pk, 'weekday': 1,
            'start_time': '09:00', 'end_time': '12:00'}).status_code, 403)
        self.assertEqual(self.client.get(url).data[0]['trainer'], self.trainer.pk)
        self.assertEqual(self.client.post('/api/v1/closed-days/', {'date': '2035-01-01'}).status_code, 403)
        self.as_user(self.admin)
        self.assertEqual(self.client.post('/api/v1/closed-days/', {'date': timezone.localtime(self.start).date().isoformat()}).status_code, 400)
        schedule = WeeklySchedule.objects.get(trainer=self.trainer)
        self.assertEqual(self.client.delete(f'/api/v1/schedules/{schedule.pk}/').status_code, 400)
        self.assertTrue(WeeklySchedule.objects.filter(pk=schedule.pk).exists())
        self.fitness_class.cancelled = True
        self.fitness_class.save()
        self.assertEqual(self.client.post('/api/v1/closed-days/', {'date': timezone.localtime(self.start).date().isoformat()}).status_code, 201)

    def test_seed_is_idempotent(self):
        with override_settings(DEBUG=True), patch.dict('os.environ', {'FITDESK_SEED_PASSWORD': 'local-demo-password'}):
            call_command('seed_demo', verbosity=0)
            call_command('seed_demo', verbosity=0)
        self.assertEqual(User.objects.filter(username='studio_admin').count(), 1)
        self.assertEqual(User.objects.filter(username__in=[f'trainer_{i}' for i in range(1, 4)]).count(), 3)
        self.assertEqual(User.objects.filter(username__in=[f'member_{i}' for i in range(1, 6)]).count(), 5)
        self.assertEqual(FitnessClass.objects.filter(title__startswith='Daily Flow').count(), 14)
