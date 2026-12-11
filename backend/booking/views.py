from django.core.exceptions import ValidationError as DjangoValidationError
from django.db import transaction
from django.utils import timezone
from rest_framework import status, serializers, viewsets
from rest_framework.decorators import action
from rest_framework.exceptions import PermissionDenied
from rest_framework.response import Response
from rest_framework.views import APIView
from .models import User, WeeklySchedule, ClosedDay, FitnessClass, Booking
from .serializers import UserSerializer, ScheduleSerializer, ClosedDaySerializer, ClassSerializer, BookingSerializer
from .services import validate_slot, notify_members


def require_role(user, *roles):
    if user.role not in roles:
        raise PermissionDenied('Your role cannot perform this action.')


class MeView(APIView):
    def get(self, request):
        return Response(UserSerializer(request.user).data)


class TrainerViewSet(viewsets.ReadOnlyModelViewSet):
    queryset = User.objects.filter(role=User.Role.TRAINER)
    serializer_class = UserSerializer


class ScheduleViewSet(viewsets.ModelViewSet):
    queryset = WeeklySchedule.objects.select_related('trainer')
    serializer_class = ScheduleSerializer
    http_method_names = ['get', 'post', 'put', 'patch', 'delete', 'head', 'options']

    def create(self, request, *args, **kwargs):
        require_role(request.user, User.Role.ADMIN, User.Role.TRAINER)
        return super().create(request, *args, **kwargs)

    def get_queryset(self):
        if self.request.user.role == User.Role.TRAINER:
            return self.queryset.filter(trainer=self.request.user)
        return self.queryset

    def _check_owner(self, trainer):
        require_role(self.request.user, User.Role.ADMIN, User.Role.TRAINER)
        if self.request.user.role == User.Role.TRAINER and trainer != self.request.user:
            raise PermissionDenied('Trainers may only edit their own schedule.')

    def perform_create(self, serializer):
        trainer = serializer.validated_data['trainer']
        self._check_owner(trainer)
        with transaction.atomic():
            instance = serializer.save()
            self._check_future_classes(instance.trainer)

    def perform_update(self, serializer):
        original_trainer = serializer.instance.trainer
        trainer = serializer.validated_data.get('trainer', original_trainer)
        self._check_owner(original_trainer)
        self._check_owner(trainer)
        with transaction.atomic():
            serializer.save()
            self._check_future_classes(original_trainer)
            if trainer != original_trainer:
                self._check_future_classes(trainer)

    def perform_destroy(self, instance):
        self._check_owner(instance.trainer)
        with transaction.atomic():
            trainer = instance.trainer
            instance.delete()
            self._check_future_classes(trainer)

    @staticmethod
    def _check_future_classes(trainer):
        for fitness_class in FitnessClass.objects.filter(trainer=trainer, starts_at__gte=timezone.now(), cancelled=False):
            try:
                validate_slot(trainer, fitness_class.starts_at, fitness_class.ends_at, fitness_class)
            except DjangoValidationError as error:
                raise serializers.ValidationError(error.messages)


class ClosedDayViewSet(viewsets.ModelViewSet):
    queryset = ClosedDay.objects.all()
    serializer_class = ClosedDaySerializer
    http_method_names = ['get', 'post', 'delete', 'head', 'options']

    def create(self, request, *args, **kwargs):
        require_role(request.user, User.Role.ADMIN)
        return super().create(request, *args, **kwargs)

    def perform_create(self, serializer):
        require_role(self.request.user, User.Role.ADMIN)
        serializer.save()

    def perform_destroy(self, instance):
        require_role(self.request.user, User.Role.ADMIN)
        instance.delete()


class ClassViewSet(viewsets.ModelViewSet):
    queryset = FitnessClass.objects.select_related('trainer').all()
    serializer_class = ClassSerializer
    http_method_names = ['get', 'post', 'head', 'options']

    def create(self, request, *args, **kwargs):
        require_role(request.user, User.Role.ADMIN)
        return super().create(request, *args, **kwargs)

    def perform_create(self, serializer):
        require_role(self.request.user, User.Role.ADMIN)
        serializer.save()

    @action(detail=True, methods=['post'])
    def reassign(self, request, pk=None):
        require_role(request.user, User.Role.ADMIN)
        trainer_id = request.data.get('trainer')
        if not trainer_id:
            raise serializers.ValidationError({'trainer': 'This field is required.'})
        with transaction.atomic():
            fitness_class = FitnessClass.objects.select_for_update().get(pk=self.get_object().pk)
            if fitness_class.cancelled or fitness_class.starts_at <= timezone.now():
                raise serializers.ValidationError('Cannot reassign a cancelled or past class.')
            try:
                trainer = User.objects.get(pk=trainer_id, role=User.Role.TRAINER)
            except (User.DoesNotExist, ValueError, TypeError):
                raise serializers.ValidationError({'trainer': 'Select a valid trainer.'})
            if trainer == fitness_class.trainer:
                raise serializers.ValidationError('The trainer is already assigned.')
            try:
                validate_slot(trainer, fitness_class.starts_at, fitness_class.ends_at, fitness_class)
            except DjangoValidationError as error:
                raise serializers.ValidationError(error.messages)
            fitness_class.trainer = trainer
            fitness_class.save(update_fields=['trainer'])
            notify_members(fitness_class, f'FitDesk class reassigned: {fitness_class.title}',
                           f'{fitness_class.title} on {fitness_class.starts_at} now has trainer {trainer.get_full_name() or trainer.username}.')
        return Response(self.get_serializer(fitness_class).data)

    @action(detail=True, methods=['post'])
    def cancel(self, request, pk=None):
        require_role(request.user, User.Role.ADMIN)
        with transaction.atomic():
            fitness_class = FitnessClass.objects.select_for_update().get(pk=self.get_object().pk)
            if fitness_class.cancelled:
                raise serializers.ValidationError('The class is already cancelled.')
            fitness_class.cancelled = True
            fitness_class.save(update_fields=['cancelled'])
            notify_members(fitness_class, f'FitDesk class cancelled: {fitness_class.title}',
                           f'{fitness_class.title} on {fitness_class.starts_at} has been cancelled.')
        return Response(self.get_serializer(fitness_class).data)

    @action(detail=True, methods=['post'])
    def book(self, request, pk=None):
        require_role(request.user, User.Role.MEMBER)
        with transaction.atomic():
            fitness_class = FitnessClass.objects.select_for_update().get(pk=self.get_object().pk)
            if fitness_class.cancelled or fitness_class.starts_at <= timezone.now():
                raise serializers.ValidationError('This class is unavailable.')
            try:
                validate_slot(fitness_class.trainer, fitness_class.starts_at, fitness_class.ends_at, fitness_class)
            except DjangoValidationError as error:
                raise serializers.ValidationError(error.messages)
            booking = Booking.objects.filter(fitness_class=fitness_class, member=request.user).first()
            if booking and not booking.cancelled:
                raise serializers.ValidationError('You have already booked this class.')
            if Booking.objects.filter(fitness_class=fitness_class, cancelled=False).count() >= fitness_class.capacity:
                raise serializers.ValidationError('This class is full.')
            if booking:
                booking.cancelled = False
                booking.save(update_fields=['cancelled'])
            else:
                booking = Booking.objects.create(fitness_class=fitness_class, member=request.user)
        return Response(BookingSerializer(booking, context={'request': request}).data, status=status.HTTP_201_CREATED)


class BookingViewSet(viewsets.ReadOnlyModelViewSet):
    serializer_class = BookingSerializer
    queryset = Booking.objects.select_related('fitness_class', 'fitness_class__trainer')

    def get_queryset(self):
        require_role(self.request.user, User.Role.MEMBER)
        return self.queryset.filter(member=self.request.user)

    @action(detail=True, methods=['post'])
    def cancel(self, request, pk=None):
        booking = self.get_object()
        with transaction.atomic():
            fitness_class = FitnessClass.objects.select_for_update().get(pk=booking.fitness_class_id)
            booking = Booking.objects.select_for_update().get(pk=booking.pk, member=request.user)
            if booking.cancelled:
                raise serializers.ValidationError('Booking already cancelled.')
            booking.cancelled = True
            booking.save(update_fields=['cancelled'])
        return Response(self.get_serializer(booking).data)
