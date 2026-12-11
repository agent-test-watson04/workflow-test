from rest_framework.routers import DefaultRouter
from .views import TrainerViewSet, ScheduleViewSet, ClosedDayViewSet, ClassViewSet, BookingViewSet

router = DefaultRouter()
router.register('trainers', TrainerViewSet, basename='trainer')
router.register('schedules', ScheduleViewSet, basename='schedule')
router.register('closed-days', ClosedDayViewSet, basename='closed-day')
router.register('classes', ClassViewSet, basename='fitness-class')
router.register('bookings', BookingViewSet, basename='booking')
urlpatterns = router.urls
